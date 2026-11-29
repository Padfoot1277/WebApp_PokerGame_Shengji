package guandan

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"upgrade-lan/internal/ws"
)

type privateWireView struct {
	Game
	Hand     []Card `json:"hand"`
	MySeat   int    `json:"mySeat"`
	Returned []bool `json:"returned"`
}
type wireReply struct {
	Type    string          `json:"type"`
	OK      bool            `json:"ok"`
	Message string          `json:"message"`
	Version int             `json:"version"`
	State   privateWireView `json:"state"`
}
type wirePeer struct {
	socket  *websocket.Conn
	mu      sync.Mutex
	view    privateWireView
	changed chan struct{}
	acks    chan wireReply
	errors  chan error
	serial  int
}

func newWirePeer(t *testing.T, address string) *wirePeer {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(address, nil)
	must(t, err)
	t.Cleanup(func() { _ = c.Close() })
	readMessage(t, c, "hello")
	must(t, c.SetReadDeadline(time.Time{}))
	p := &wirePeer{socket: c, changed: make(chan struct{}, 1), acks: make(chan wireReply, 1), errors: make(chan error, 1)}
	go func() {
		for {
			var message wireReply
			if err := c.ReadJSON(&message); err != nil {
				p.errors <- err
				return
			}
			switch message.Type {
			case "snapshot":
				p.mu.Lock()
				p.view = message.State
				p.mu.Unlock()
				select {
				case p.changed <- struct{}{}:
				default:
				}
			case "ack":
				p.acks <- message
			}
		}
	}()
	return p
}
func (p *wirePeer) atVersion(t *testing.T, version int) privateWireView {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		p.mu.Lock()
		v := p.view
		p.mu.Unlock()
		if v.Phase != "" && v.Version >= version {
			return v
		}
		select {
		case <-p.changed:
		case err := <-p.errors:
			t.Fatal(err)
		case <-deadline.C:
			t.Fatal("snapshot timed out")
		}
	}
}
func (p *wirePeer) send(t *testing.T, typ string, payload any) privateWireView {
	t.Helper()
	// Keep the real transport's request budget enabled during the exercise.
	time.Sleep(35 * time.Millisecond)
	p.serial++
	must(t, p.socket.WriteJSON(map[string]any{"type": typ, "reqId": fmt.Sprint(p.serial), "payload": payload}))
	select {
	case a := <-p.acks:
		if !a.OK {
			t.Fatalf("%s: %s", typ, a.Message)
		}
		return p.atVersion(t, a.Version)
	case err := <-p.errors:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("ack timed out")
	}
	return privateWireView{}
}

func TestWebSocketTwoCompleteRoundsAndTribute(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	manager := NewManager()
	hub := ws.NewHub()
	go hub.Run()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ws.ServeWS(hub, manager, w, r) }))
	defer server.Close()
	address := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/guandan?room=two-rounds"
	peers := make([]*wirePeer, 4)
	for i := range peers {
		p := newWirePeer(t, fmt.Sprintf("%s&name=player%d", address, i))
		peers[i] = p
		p.send(t, "room.sit", map[string]int{"seat": i})
		p.send(t, "game.ready", map[string]any{})
	}
	state := peers[0].send(t, "game.start", map[string]any{})
	for round := 1; round <= 2; round++ {
		steps := 0
		// A fixed command script exercises the complete public protocol: each
		// leader plays one card and everyone else passes. This is a lifecycle
		// test, not a production bot or a strategy-strength comparison.
		for state.Phase == "play" || state.Phase == "return" || state.Phase == "tribute" {
			steps++
			if steps > 500 {
				t.Fatal("round did not settle")
			}
			if state.Phase == "tribute" {
				for _, tr := range state.Tributes {
					if !tr.Submitted {
						v := peers[tr.From].atVersion(t, state.Version)
						g := state.Game
						g.Hands[tr.From] = v.Hand
						state = peers[tr.From].send(t, "game.tribute", map[string]any{"cardIds": []int{g.largestTribute(tr.From).ID}})
						break
					}
				}
			} else if state.Phase == "return" {
				for i, tr := range state.Tributes {
					if state.Returned[i] {
						continue
					}
					v := peers[tr.To].atVersion(t, state.Version)
					card := v.Hand[0]
					for _, c := range v.Hand {
						if c.Rank < card.Rank {
							card = c
						}
					}
					state = peers[tr.To].send(t, "game.return", map[string]any{"cardIds": []int{card.ID}})
					break
				}
			} else {
				seat := state.Turn
				v := peers[seat].atVersion(t, state.Version)
				if state.Last == nil {
					state = peers[seat].send(t, "game.play", map[string]any{"cardIds": []int{v.Hand[0].ID}})
				} else {
					state = peers[seat].send(t, "game.pass", map[string]any{})
				}
			}
		}
		if state.Phase != "settle" || state.Round != round || len(state.Finish) != 4 {
			t.Fatal("round settlement missing")
		}
		if round == 1 {
			for _, p := range peers {
				p.send(t, "game.ready", map[string]any{})
			}
			state = peers[0].send(t, "game.start", map[string]any{})
			if state.Round != 2 {
				t.Fatal("next round did not start")
			}
		}
	}
	for seat, p := range peers {
		v := p.atVersion(t, state.Version)
		if v.MySeat != seat || v.Phase != "settle" {
			t.Fatal("four clients did not converge")
		}
		if raw, _ := json.Marshal(v); len(raw) == 0 {
			t.Fatal("invalid snapshot")
		}
	}
}
