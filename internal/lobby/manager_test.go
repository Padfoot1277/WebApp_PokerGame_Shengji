package lobby

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"upgrade-lan/internal/guandan"
	"upgrade-lan/internal/room"
	"upgrade-lan/internal/ws"
)

func read(t *testing.T, c *websocket.Conn, typ string) map[string]any {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
	for {
		var m map[string]any
		if err := c.ReadJSON(&m); err != nil {
			t.Fatal(err)
		}
		if m["type"] == typ {
			return m
		}
	}
}
func command(t *testing.T, c *websocket.Conn, typ string, p any, id string) map[string]any {
	t.Helper()
	if err := c.WriteJSON(map[string]any{"type": typ, "payload": p, "reqId": id}); err != nil {
		t.Fatal(err)
	}
	for {
		a := read(t, c, "ack")
		if a["reqId"] == id {
			return a
		}
	}
}
func state(t *testing.T, c *websocket.Conn, seat int) map[string]any {
	t.Helper()
	for {
		s := read(t, c, "snapshot")["state"].(map[string]any)
		if int(s["mySeat"].(float64)) == seat {
			return s
		}
	}
}
func TestHostSettingsSwitchAndGuandanPlaceholders(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	u, g := room.NewManager(), guandan.NewManager()
	m := New(u, g, u.HasRoom, g.HasRoom)
	hub := ws.NewHub()
	go hub.Run()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mode := "upgrade"
		if strings.HasSuffix(r.URL.Path, "guandan") {
			mode = "guandan"
		}
		ws.ServeWS(hub, m.Router(mode), w, r)
	}))
	defer server.Close()
	base := "ws" + strings.TrimPrefix(server.URL, "http")
	dial := func(path, name, token string) (*websocket.Conn, map[string]any) {
		q := url.Values{"room": {"same-code"}, "name": {name}}
		if token != "" {
			q.Set("token", token)
		}
		c, _, err := websocket.DefaultDialer.Dial(base+path+"?"+q.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c, read(t, c, "hello")
	}
	a, ha := dial("/ws", "first", "")
	sa := state(t, a, -1)
	if sa["isHost"] != true {
		t.Fatal("first entrant is not host")
	}
	b, hb := dial("/ws", "second", "")
	if state(t, b, -1)["isHost"] != false {
		t.Fatal("second entrant became host")
	}
	if command(t, b, "room.add_bot", map[string]any{}, "forbidden")["ok"] != false {
		t.Fatal("non-host added bot")
	}
	if command(t, a, "room.sit", map[string]int{"seat": 0}, "sit")["ok"] != true {
		t.Fatal("host sit")
	}
	if command(t, a, "room.configure", map[string]any{"recordEnabled": true}, "record")["ok"] != true {
		t.Fatal("host record setting")
	}
	if command(t, b, "room.configure", map[string]any{"game": "guandan"}, "bad-switch")["ok"] != false {
		t.Fatal("non-host switched game")
	}
	if command(t, a, "room.configure", map[string]any{"game": "guandan"}, "switch")["ok"] != true {
		t.Fatal("switch failed")
	}
	if read(t, a, "room.redirect")["game"] != "guandan" || read(t, b, "room.redirect")["game"] != "guandan" {
		t.Fatal("room members not redirected")
	}
	ag, _ := dial("/ws/guandan", "first", ha["token"].(string))
	if state(t, ag, 0)["isHost"] != true {
		t.Fatal("host/seat lost during switch")
	}
	bg, _ := dial("/ws/guandan", "second", hb["token"].(string))
	state(t, bg, -1)
	if command(t, bg, "room.add_bot", map[string]any{}, "gd-forbidden")["ok"] != false {
		t.Fatal("non-host added Guandan bot")
	}
	if command(t, bg, "room.configure", map[string]any{"recordEnabled": true}, "gd-record-forbidden")["ok"] != false {
		t.Fatal("non-host changed Guandan recorder")
	}
	for _, event := range []string{"room.add_bot", "room.remove_bot", "room.configure"} {
		payload := map[string]any{}
		if event == "room.configure" {
			payload["recordEnabled"] = true
		}
		ack := command(t, ag, event, payload, event)
		if ack["ok"] != true {
			t.Fatalf("implemented request: %v", ack)
		}
	}
	if command(t, ag, "room.configure", map[string]any{"game": "upgrade"}, "back")["ok"] != true {
		t.Fatal("switch back")
	}
	read(t, ag, "room.redirect")
	read(t, bg, "room.redirect")
	au, _ := dial("/ws", "first", ha["token"].(string))
	s := state(t, au, 0)
	if s["isHost"] != true {
		t.Fatal("host lost on second switch")
	}
	// The saved host and selected game survive a wrapper restart.
	saved, exists, err := m.detect("same-code")
	if err != nil || !exists || saved.Owner == "" || saved.Game != "upgrade" {
		raw, _ := json.Marshal(saved)
		t.Fatalf("saved metadata %s %v", raw, err)
	}
}
