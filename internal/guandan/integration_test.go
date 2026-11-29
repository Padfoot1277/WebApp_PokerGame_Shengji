package guandan

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"upgrade-lan/internal/ws"
)

func readMessage(t *testing.T, c *websocket.Conn, typ string) map[string]json.RawMessage {
	t.Helper()
	must(t, c.SetReadDeadline(time.Now().Add(5*time.Second)))
	for {
		var m map[string]json.RawMessage
		must(t, c.ReadJSON(&m))
		if string(m["type"]) == `"`+typ+`"` {
			return m
		}
	}
}

func TestBotSchedulerOverWebSocket(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	manager := NewManager()
	hub := ws.NewHub()
	go hub.Run()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ws.ServeWS(hub, manager, w, r) }))
	defer server.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/guandan?room=botwire&name=human", nil)
	must(t, err)
	defer c.Close()
	readMessage(t, c, "hello")
	readMessage(t, c, "snapshot")
	wireCommand(t, c, "room.sit", "sit", map[string]int{"seat": 0})
	wireCommand(t, c, "room.add_bot", "bot", map[string]any{})
	wireCommand(t, c, "room.set_record", "record", map[string]bool{"recordEnabled": true})
	// A fixed small position exercises the actual delayed scheduler and public
	// record payload without adding another full random game to the eval budget.
	manager.mu.Lock()
	r := manager.rooms["botwire"]
	r.Game.Phase = "play"
	r.Game.Turn = 1
	r.Game.Hands[0] = []Card{{1, "S", 3}}
	r.Game.Hands[1] = []Card{{2, "S", 4}, {3, "S", 5}}
	r.Game.Hands[2] = []Card{{4, "S", 10}}
	r.Game.Hands[3] = []Card{{5, "S", 11}}
	manager.broadcast("botwire", r)
	manager.mu.Unlock()
	for {
		snap := readMessage(t, c, "snapshot")
		var v struct {
			Last   *Move  `json:"last"`
			Record []int  `json:"record"`
			Hand   []Card `json:"hand"`
		}
		must(t, json.Unmarshal(snap["state"], &v))
		if v.Last != nil {
			if v.Last.Cards[0].Rank != 4 || len(v.Hand) != 1 || v.Record[2] != 7 {
				t.Fatal("bad bot move/record", v)
			}
			break
		}
	}
}
func wireCommand(t *testing.T, c *websocket.Conn, typ, id string, payload any) map[string]json.RawMessage {
	t.Helper()
	must(t, c.WriteJSON(map[string]any{"type": typ, "reqId": id, "payload": payload}))
	a := readMessage(t, c, "ack")
	if string(a["ok"]) != "true" {
		t.Fatalf("%s rejected: %s", typ, a["message"])
	}
	return readMessage(t, c, "snapshot")
}
func TestWebSocketFourPlayersObserverAndReconnect(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	manager := NewManager()
	hub := ws.NewHub()
	go hub.Run()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ws.ServeWS(hub, manager, w, r) }))
	defer server.Close()
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/guandan?room=network"
	clients := make([]*websocket.Conn, 4)
	tokens := make([]string, 4)
	for i := range clients {
		c, _, err := websocket.DefaultDialer.Dial(endpoint+"&name="+url.QueryEscape(string(rune('A'+i))), nil)
		must(t, err)
		defer c.Close()
		clients[i] = c
		hello := readMessage(t, c, "hello")
		must(t, json.Unmarshal(hello["token"], &tokens[i]))
		readMessage(t, c, "snapshot")
		wireCommand(t, c, "room.sit", "sit", map[string]int{"seat": i})
		wireCommand(t, c, "game.ready", "ready", map[string]any{})
	}
	started := wireCommand(t, clients[0], "game.start", "start", map[string]any{})
	var state struct {
		Phase  string `json:"phase"`
		Hand   []Card `json:"hand"`
		Turn   int    `json:"turn"`
		MySeat int    `json:"mySeat"`
	}
	must(t, json.Unmarshal(started["state"], &state))
	if state.Phase != "play" || len(state.Hand) != 27 {
		t.Fatal("not dealt")
	}
	observer, _, err := websocket.DefaultDialer.Dial(endpoint+"&name=observer", nil)
	must(t, err)
	defer observer.Close()
	readMessage(t, observer, "hello")
	snap := readMessage(t, observer, "snapshot")
	must(t, json.Unmarshal(snap["state"], &state))
	if len(state.Hand) != 0 || state.MySeat != -1 {
		t.Fatal("observer hand leak")
	}
	turn := state.Turn
	// Reconnect using the signed identity: the same hand and seat must return.
	clients[turn].Close()
	reconnected, _, err := websocket.DefaultDialer.Dial(endpoint+"&token="+url.QueryEscape(tokens[turn]), nil)
	must(t, err)
	defer reconnected.Close()
	readMessage(t, reconnected, "hello")
	snap = readMessage(t, reconnected, "snapshot")
	must(t, json.Unmarshal(snap["state"], &state))
	if state.MySeat != turn || len(state.Hand) != 27 {
		t.Fatal("reconnect lost private seat")
	}
	id := state.Hand[0].ID
	snap = wireCommand(t, reconnected, "game.play", "play", map[string]any{"cardIds": []int{id}})
	must(t, json.Unmarshal(snap["state"], &state))
	if len(state.Hand) != 26 {
		t.Fatal("play not applied")
	}
	// Lost acknowledgements are safe to retry over the real transport.
	snap = wireCommand(t, reconnected, "game.play", "play", map[string]any{"cardIds": []int{id}})
	must(t, json.Unmarshal(snap["state"], &state))
	if len(state.Hand) != 26 {
		t.Fatal("duplicate play applied")
	}
}
