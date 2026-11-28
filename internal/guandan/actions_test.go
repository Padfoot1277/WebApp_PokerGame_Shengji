package guandan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func playingRoom(t *testing.T) (*Manager, []*testClient) {
	t.Helper()
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	cs := make([]*testClient, 4)
	for i := range cs {
		cs[i] = &testClient{uid: string(rune('a' + i)), room: "r"}
		m.OnConnect(cs[i])
		command(t, m, cs[i], "room.sit", map[string]int{"seat": i}, true)
		command(t, m, cs[i], "game.ready", map[string]any{}, true)
	}
	command(t, m, cs[0], "game.start", map[string]any{}, true)
	return m, cs
}
func command(t *testing.T, m *Manager, c *testClient, typ string, p any, ok bool) {
	t.Helper()
	if typ == "room.approve" || typ == "room.cancel" {
		if object, yes := p.(map[string]any); yes && object["actionId"] == nil {
			if a := m.rooms[c.room].Action; a != nil {
				object["actionId"] = a.ID
			}
		}
	}
	m.OnMessage(c, typ, mustJSON(p), typ+time.Now().Format("150405.000000000"))
	if ack := c.lastAck(t); ack.OK != ok {
		t.Fatalf("%s: %+v", typ, ack)
	}
}
func TestReplacementRequiresAllOriginalOnlinePlayers(t *testing.T) {
	m, cs := playingRoom(t)
	r := m.rooms["r"]
	hand := mustJSON(r.Game.Hands[3])
	turn := r.Game.Turn
	m.OnDisconnect(cs[3])
	sub := &testClient{uid: "sub", room: "r"}
	m.OnConnect(sub)
	command(t, m, sub, "room.request_replace", map[string]int{"seat": 3}, true)
	command(t, m, sub, "room.approve", map[string]any{}, false)
	for _, c := range cs[:2] {
		command(t, m, c, "room.approve", map[string]any{}, true)
	}
	if r.Game.SeatOf("sub") != -1 || len(snapshot("r", r, "sub")["hand"].([]Card)) != 0 {
		t.Fatal("unapproved substitute saw hand")
	}
	if strings.Contains(string(mustJSON(snapshot("r", r, "watch"))), `"applicant"`) {
		t.Fatal("private identity leaked")
	}
	command(t, m, cs[2], "room.approve", map[string]any{}, true)
	if r.Action != nil || r.Game.SeatOf("sub") != 3 || r.Game.Turn != turn || string(mustJSON(r.Game.Hands[3])) != string(hand) {
		t.Fatal("substitution did not preserve game")
	}
	if len(snapshot("r", r, "sub")["hand"].([]Card)) != 27 {
		t.Fatal("substitute missing hand")
	}
	m.OnConnect(cs[3])
	if snapshot("r", r, cs[3].uid)["mySeat"] != -1 {
		t.Fatal("old identity reclaimed replacement seat")
	}
}
func TestReconnectDisconnectAndCancelInvalidateVotes(t *testing.T) {
	m, cs := playingRoom(t)
	r := m.rooms["r"]
	sub := &testClient{uid: "sub", room: "r"}
	m.OnConnect(sub)
	m.OnDisconnect(cs[3])
	command(t, m, sub, "room.request_replace", map[string]int{"seat": 3}, true)
	command(t, m, cs[0], "room.approve", map[string]any{}, true)
	m.OnConnect(cs[3])
	if r.Action != nil || r.Game.SeatOf(cs[3].uid) != 3 {
		t.Fatal("reconnect must cancel substitution")
	}
	command(t, m, cs[1], "room.approve", map[string]any{}, false)
	command(t, m, sub, "room.request_replace", map[string]int{"seat": 3}, false)
	m.OnDisconnect(cs[3])
	command(t, m, sub, "room.request_replace", map[string]int{"seat": 3}, true)
	m.OnDisconnect(cs[1])
	if r.Action != nil {
		t.Fatal("disconnect reduced electorate without cancelling")
	}
	m.OnConnect(cs[1])
	command(t, m, sub, "room.request_replace", map[string]int{"seat": 3}, true)
	command(t, m, cs[0], "room.cancel", map[string]any{}, true)
	if r.Action != nil {
		t.Fatal("cancel")
	}
	command(t, m, sub, "room.request_replace", map[string]int{"seat": 3}, true)
	m.OnDisconnect(sub)
	if r.Action != nil {
		t.Fatal("applicant disconnected")
	}
}
func TestResetNeedsConsentAndReleasesOfflineSeats(t *testing.T) {
	m, cs := playingRoom(t)
	r := m.rooms["r"]
	r.Game.Levels = [2]int{8, 11}
	m.OnDisconnect(cs[3])
	command(t, m, cs[0], "room.request_reset", map[string]any{}, true)
	command(t, m, cs[1], "room.approve", map[string]any{}, true)
	if r.Game.Phase != "play" || r.Game.Levels[0] != 8 {
		t.Fatal("reset before unanimous consent")
	}
	command(t, m, cs[2], "room.approve", map[string]any{}, true)
	if r.Game.Phase != "lobby" || r.Game.Levels != [2]int{2, 2} || r.Game.Seats[3].UID != "" || len(r.Game.Hands[0]) != 0 || r.Game.Round != 0 {
		t.Fatal("reset did not clear match")
	}
	if r.Game.SeatOf(cs[0].uid) != 0 || r.Game.Seats[0].Ready {
		t.Fatal("online player seat/ready")
	}
	restored := NewManager()
	restored.OnConnect(cs[0])
	if restored.rooms["r"].Game.Phase != "lobby" {
		t.Fatal("reset was not saved")
	}
}
func TestProposalSaveFailureExpiryAndRestart(t *testing.T) {
	m, cs := playingRoom(t)
	r := m.rooms["r"]
	command(t, m, cs[0], "room.request_reset", map[string]any{}, true)
	path := m.dir
	block := filepath.Join(t.TempDir(), "file")
	must(t, os.WriteFile(block, []byte("x"), 0600))
	m.dir = block
	command(t, m, cs[1], "room.approve", map[string]any{}, false)
	if r.Action.Votes[1] {
		t.Fatal("failed save committed vote")
	}
	m.dir = path
	restored := NewManager()
	restored.OnConnect(cs[0])
	if restored.rooms["r"].Action != nil {
		t.Fatal("proposal survived process restart")
	}
	r.Action.Created = time.Now().Add(-6 * time.Minute)
	m.CleanupExpired(time.Now())
	if r.Action != nil {
		t.Fatal("proposal did not expire")
	}
}
func TestBetweenRoundsVacatedSeatCanBeFilledWithoutLeakingOldHand(t *testing.T) {
	m, cs := playingRoom(t)
	r := m.rooms["r"]
	r.Game.Phase = "settle"
	command(t, m, cs[3], "room.leave", map[string]any{}, true)
	if len(r.Game.Hands[3]) != 0 {
		t.Fatal("departing hand retained")
	}
	sub := &testClient{uid: "sub", room: "r"}
	m.OnConnect(sub)
	command(t, m, sub, "room.sit", map[string]int{"seat": 3}, true)
	v := snapshot("r", r, "sub")
	raw, _ := json.Marshal(v["hand"])
	if string(raw) != "[]" {
		t.Fatal("new player saw previous player's hand")
	}
}

func TestDelayedApprovalCannotConfirmDifferentProposal(t *testing.T) {
	m, cs := playingRoom(t)
	r := m.rooms["r"]
	command(t, m, cs[0], "room.request_reset", map[string]any{}, true)
	oldID := r.Action.ID
	command(t, m, cs[0], "room.cancel", map[string]any{}, true)
	command(t, m, cs[0], "room.request_reset", map[string]any{}, true)
	command(t, m, cs[1], "room.approve", map[string]any{"actionId": oldID}, false)
	if r.Action.Votes[1] {
		t.Fatal("delayed approval applied to new proposal")
	}
}
