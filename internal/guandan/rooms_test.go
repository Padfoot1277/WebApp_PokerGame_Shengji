package guandan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"upgrade-lan/internal/transport"
)

type testClient struct {
	uid      string
	room     string
	messages []map[string]json.RawMessage
	closed   bool
}

func (c *testClient) UID() string    { return c.uid }
func (c *testClient) RoomID() string { return c.room }
func (c *testClient) Name() string   { return "玩家" + c.uid }
func (c *testClient) Token() string  { return "test-token" }
func (c *testClient) Close() error   { c.closed = true; return nil }
func (c *testClient) SendJSON(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var msg map[string]json.RawMessage
	err = json.Unmarshal(raw, &msg)
	c.messages = append(c.messages, msg)
	return err
}
func (c *testClient) lastAck(t *testing.T) receipt {
	t.Helper()
	for i := len(c.messages) - 1; i >= 0; i-- {
		if string(c.messages[i]["type"]) == `"ack"` {
			var a struct {
				ID      string `json:"reqId"`
				OK      bool   `json:"ok"`
				Message string `json:"message"`
			}
			must(t, json.Unmarshal(mustJSON(c.messages[i]), &a))
			return receipt{a.ID, a.OK, a.Message}
		}
	}
	t.Fatal("missing ack")
	return receipt{}
}
func mustJSON(v any) []byte { raw, _ := json.Marshal(v); return raw }

func TestRoomReadyIdempotencyPrivacyAndRestore(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	clients := make([]*testClient, 4)
	for i := 0; i < 4; i++ {
		c := &testClient{uid: string(rune('a' + i)), room: "room1"}
		clients[i] = c
		m.OnConnect(c)
		m.OnMessage(c, "room.sit", mustJSON(map[string]int{"seat": i}), "sit")
		if !c.lastAck(t).OK {
			t.Fatal("sit")
		}
		m.OnMessage(c, "game.ready", []byte(`{}`), "ready")
	}
	// Retrying a toggle must return the receipt instead of toggling it back.
	m.OnMessage(clients[0], "game.ready", []byte(`{}`), "ready")
	if !m.rooms["room1"].Game.Seats[0].Ready {
		t.Fatal("duplicate toggle applied twice")
	}
	m.OnMessage(clients[0], "game.start", []byte(`{}`), "start")
	if !clients[0].lastAck(t).OK {
		t.Fatal(clients[0].lastAck(t))
	}
	r := m.rooms["room1"]
	version := r.Game.Version
	observer := &testClient{uid: "watch", room: "room1"}
	m.OnConnect(observer)
	s := snapshot("room1", r, "watch")
	if len(s["hand"].([]Card)) != 0 || s["mySeat"] != -1 {
		t.Fatal("observer received cards")
	}
	if _, ok := s["hands"]; ok {
		t.Fatal("all hands leaked")
	}
	for i, c := range clients {
		v := snapshot("room1", r, c.uid)
		if len(v["hand"].([]Card)) != 27 || v["mySeat"] != i {
			t.Fatal("wrong private hand")
		}
		raw := string(mustJSON(v))
		if strings.Contains(raw, `"uid"`) {
			t.Fatal("private identity leaked")
		}
	}
	m.OnMessage(observer, "game.pass", []byte(`{}`), "illegal")
	if observer.lastAck(t).OK {
		t.Fatal("observer operated")
	}
	// Analyze is read-only and does not expose someone else's hand.
	m.OnMessage(observer, "game.analyze", []byte(`{"cardIds":[0]}`), "analyze")
	if observer.lastAck(t).OK {
		t.Fatal("observer analyzed private cards")
	}
	turn := r.Game.Turn
	id := r.Game.Hands[turn][0].ID
	m.OnMessage(clients[turn], "game.play", mustJSON(map[string]any{"cardIds": []int{id}}), "play")
	if !clients[turn].lastAck(t).OK {
		t.Fatal("play")
	}
	m.OnMessage(clients[turn], "game.play", mustJSON(map[string]any{"cardIds": []int{id}}), "play")
	if r.Game.Version != version+1 || len(r.Game.Hands[turn]) != 26 {
		t.Fatal("duplicate play applied twice")
	}
	// A new manager represents a process restart with the same data directory.
	restored := NewManager()
	restored.OnConnect(clients[turn])
	rr := restored.rooms["room1"]
	if rr.Game.Turn != r.Game.Turn || len(rr.Game.Hands[turn]) != 26 || rr.Game.SeatOf(clients[turn].uid) != turn {
		t.Fatal("restore lost game state or seat")
	}
	restored.OnMessage(clients[turn], "game.play", mustJSON(map[string]any{"cardIds": []int{id}}), "play")
	if !clients[turn].lastAck(t).OK || rr.Game.Version != r.Game.Version {
		t.Fatal("receipt not restored")
	}
	// Replaced connection's disconnect must not mark the new connection offline.
	replacement := &testClient{uid: clients[turn].uid, room: "room1"}
	restored.OnConnect(replacement)
	restored.OnDisconnect(clients[turn])
	if rr.clients[replacement.uid] != replacement {
		t.Fatal("stale disconnect removed replacement")
	}
	other := &testClient{uid: "other", room: "room2"}
	restored.OnConnect(other)
	if restored.rooms["room2"].Game.Phase != "lobby" {
		t.Fatal("room isolation")
	}
}

func TestStorageFailureRollsBackAndExpiry(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	c := &testClient{uid: "a", room: "r"}
	m.OnConnect(c)
	// Use a regular file as a directory to force persistence failure.
	block := filepath.Join(t.TempDir(), "file")
	must(t, os.WriteFile(block, []byte("x"), 0600))
	m.dir = block
	m.OnMessage(c, "room.sit", []byte(`{"seat":0}`), "sit")
	if c.lastAck(t).OK || m.rooms["r"].Game.SeatOf("a") >= 0 {
		t.Fatal("failed save committed state")
	}
	m.dir = filepath.Join(t.TempDir(), "guandan")
	m.OnMessage(c, "room.sit", []byte(`{"seat":0}`), "sit")
	if !c.lastAck(t).OK {
		t.Fatal("rolled back receipt prevented retry")
	}
	m.rooms["r"].Updated = time.Now().Add(-25 * time.Hour)
	m.CleanupExpired(time.Now())
	if !c.closed || m.rooms["r"] != nil {
		t.Fatal("expired room not removed")
	}
	if _, err := os.Stat(m.path("r")); !os.IsNotExist(err) {
		t.Fatal("expired save retained")
	}
}

func TestPendingReturnHiddenFromSpectators(t *testing.T) {
	g := fixture()
	g.LastFinish = []int{0, 2, 1, 3}
	g.setupTribute()
	submitAllTributes(t, &g)
	must(t, g.Return(g.Tributes[0].To, []int{botReturn(&g, g.Tributes[0].To)}))
	r := &room{savedRoom: savedRoom{Game: g}, clients: map[string]transport.Client{}}
	v := snapshot("r", r, "observer")
	if v["tributes"].([]Tribute)[0].Returned != nil || !v["returned"].([]bool)[0] {
		t.Fatal("pending return should be hidden, status visible")
	}
}
