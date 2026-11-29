package guandan

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func submitAllTributes(t *testing.T, g *Game) {
	t.Helper()
	for g.Phase == "tribute" {
		done := false
		for _, tr := range g.Tributes {
			if !tr.Submitted {
				must(t, g.GiveTribute(tr.From, []int{g.largestTribute(tr.From).ID}))
				done = true
				break
			}
		}
		if !done {
			t.Fatal("tribute phase stalled")
		}
	}
}

func TestManualTributeValidationAndAtomicDelivery(t *testing.T) {
	g := fixture()
	g.LastFinish = []int{0, 2, 1, 3}
	g.Hands[1] = []Card{{10, "S", 14}, {11, "H", 2}, {12, "C", 3}}
	g.Hands[3] = []Card{{30, "C", 13}, {31, "D", 4}}
	beforeHands := string(mustJSON(g.Hands))
	g.setupTribute()
	if g.Phase != "tribute" || string(mustJSON(g.Hands)) != beforeHands {
		t.Fatal("automatically transferred tribute")
	}
	before := string(mustJSON(g))
	for _, tc := range []struct {
		seat int
		ids  []int
	}{{0, []int{0}}, {1, []int{12}}, {1, []int{11}}, {1, []int{999}}, {1, []int{10, 12}}} {
		if g.GiveTribute(tc.seat, tc.ids) == nil {
			t.Fatal("accepted invalid tribute", tc)
		}
		if before != string(mustJSON(g)) {
			t.Fatal("invalid tribute mutated state")
		}
	}
	must(t, g.GiveTribute(1, []int{10}))
	if g.Phase != "tribute" || string(mustJSON(g.Hands)) != beforeHands {
		t.Fatal("double tribute delivered early")
	}
	if g.GiveTribute(1, []int{10}) == nil {
		t.Fatal("duplicate confirmation accepted")
	}
	r := &room{savedRoom: savedRoom{Game: g}}
	v := snapshot("r", r, "observer")
	if v["tributes"].([]Tribute)[0].Card.Rank != 0 {
		t.Fatal("early tribute revealed")
	}
	// Persist and resume while only one of the two givers has confirmed.
	var restored Game
	must(t, json.Unmarshal(mustJSON(g), &restored))
	g = restored
	must(t, g.GiveTribute(3, []int{30}))
	if g.Phase != "return" || g.Tributes[0].To != 0 || g.Turn != 1 {
		t.Fatal("routing", g.Tributes)
	}
	if len(g.ExchangeLog) < 3 {
		t.Fatal("missing clear exchange events")
	}
}

func TestManualTributeAllowsEitherEqualMaximum(t *testing.T) {
	g := fixture()
	g.Level = 5
	g.LastFinish = []int{0, 1, 2, 3}
	g.Hands[3] = []Card{{30, "S", 5}, {31, "D", 5}, {32, "H", 5}, {33, "C", 14}}
	g.setupTribute()
	must(t, g.GiveTribute(3, []int{31}))
	if g.Tributes[0].Card.ID != 31 {
		t.Fatal("did not allow choice between equal maximum cards")
	}
}

func TestManualTributeAntiAndLegacyReturnCompatibility(t *testing.T) {
	for _, finish := range [][]int{{0, 1, 2, 3}, {0, 2, 1, 3}} {
		g := fixture()
		g.LastFinish = finish
		giver := finish[3]
		g.Hands[giver] = []Card{{60, "BJ", 16}, {61, "BJ", 16}, {62, "C", 3}}
		g.setupTribute()
		if g.Phase != "play" || g.Turn != finish[0] || len(g.Tributes) != 0 || len(g.ExchangeLog) != 1 {
			t.Fatal("anti-tribute failed")
		}
	}
	g := fixture()
	g.LastFinish = []int{0, 2, 1, 3}
	g.legacySetupTribute()
	r := &room{savedRoom: savedRoom{Game: g}}
	for _, tr := range snapshot("legacy", r, "observer")["tributes"].([]Tribute) {
		if !tr.Submitted {
			t.Fatal("legacy return displayed as unsubmitted tribute")
		}
	}
	for g.Phase == "return" {
		for _, tr := range g.Tributes {
			if tr.Returned == nil {
				must(t, g.Return(tr.To, []int{botReturn(&g, tr.To)}))
				break
			}
		}
	}
	if g.Phase != "play" {
		t.Fatal("legacy return blocked")
	}
}

func TestManualTributeRoomReceiptsAndRestart(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	c := &testClient{uid: "d", room: "manual"}
	m.OnConnect(c)
	m.mu.Lock()
	r := m.rooms[c.room]
	r.Game = fixture()
	r.Game.Seats[3].UID = c.uid
	r.Game.LastFinish = []int{0, 1, 2, 3}
	r.Game.setupTribute()
	m.mu.Unlock()
	m.OnMessage(c, "game.tribute", mustJSON(map[string]any{"cardIds": []int{999}}), "bad")
	if c.lastAck(t).OK {
		t.Fatal("accepted foreign card")
	}
	m.mu.Lock()
	id := r.Game.largestTribute(3).ID
	m.mu.Unlock()
	raw := mustJSON(map[string]any{"cardIds": []int{id}})
	m.OnMessage(c, "game.tribute", raw, "give")
	if !c.lastAck(t).OK {
		t.Fatal(c.lastAck(t))
	}
	m.OnMessage(c, "game.tribute", raw, "give")
	if !c.lastAck(t).OK {
		t.Fatal("retry not idempotent")
	}
	next := NewManager()
	next.OnConnect(c)
	next.mu.Lock()
	defer next.mu.Unlock()
	if next.rooms[c.room].Game.Phase != "return" || len(next.rooms[c.room].Game.ExchangeLog) == 0 {
		t.Fatal("lost phase or events on restart")
	}
}

// Scope-specific replacement for play-strength evaluation: verify the new
// explicit bot protocol preserves the frozen automatic exchange on the exact
// same hands. Role swaps cover each team as bots; no strategy claim is made.
func TestTributeProtocolPairs(t *testing.T) {
	dir := os.Getenv("GUANDAN_TRIBUTE_EVAL_DIR")
	if dir == "" {
		t.Skip("explicit exchange-flow calibration")
	}
	type trial struct {
		Seed    int64
		Initial Game
		Final   Game
		BotTeam int
		Events  []string
	}
	trials := []trial{}
	for i := 0; i < 16; i++ {
		seed := int64(202611295000 + i)
		rng := rand.New(rand.NewSource(seed))
		g := NewGame()
		must(t, g.Deal())
		deck := []Card{}
		for _, h := range g.Hands {
			deck = append(deck, h...)
		}
		sort.Slice(deck, func(a, b int) bool { return deck[a].ID < deck[b].ID })
		rng.Shuffle(len(deck), func(a, b int) { deck[a], deck[b] = deck[b], deck[a] })
		g.Level = 2 + i%13
		g.Phase = "play"
		g.ExchangeLog = nil
		g.ExchangeReason = ""
		if i%2 == 0 {
			g.LastFinish = []int{0, 2, 1, 3}
		} else {
			g.LastFinish = []int{1, 0, 3, 2}
		}
		for s := 0; s < 4; s++ {
			g.Hands[s] = append([]Card(nil), deck[s*27:(s+1)*27]...)
		}
		var expected Game
		must(t, json.Unmarshal(mustJSON(g), &expected))
		expected.legacySetupTribute()
		for side := 0; side < 2; side++ {
			var actual Game
			must(t, json.Unmarshal(mustJSON(g), &actual))
			for seat := range actual.Seats {
				actual.Seats[seat].IsBot = seat%2 == side
			}
			actual.setupTribute()
			for actual.Phase == "tribute" {
				for _, tr := range actual.Tributes {
					if tr.Submitted {
						continue
					}
					if actual.Seats[tr.From].IsBot {
						r := room{savedRoom: savedRoom{Game: actual}}
						must(t, r.botStep())
						actual = r.Game
					} else {
						must(t, actual.GiveTribute(tr.From, []int{actual.largestTribute(tr.From).ID}))
					}
					break
				}
			}
			for s := 0; s < 4; s++ {
				sort.Slice(actual.Hands[s], func(a, b int) bool { return actual.Hands[s][a].ID < actual.Hands[s][b].ID })
				sort.Slice(expected.Hands[s], func(a, b int) bool { return expected.Hands[s][a].ID < expected.Hands[s][b].ID })
			}
			if !reflect.DeepEqual(actual.Hands, expected.Hands) || actual.Phase != expected.Phase || actual.Turn != expected.Turn {
				t.Fatalf("exchange changed seed %d side %d", seed, side)
			}
			// Complete returns under both role assignments, preserving card counts.
			for actual.Phase == "return" {
				for _, tr := range actual.Tributes {
					if tr.Returned == nil {
						must(t, actual.Return(tr.To, []int{botReturn(&actual, tr.To)}))
						break
					}
				}
			}
			for _, h := range actual.Hands {
				if len(h) != 27 {
					t.Fatal("cards not conserved")
				}
			}
			trials = append(trials, trial{seed, g, actual, side, actual.ExchangeLog})
		}
	}
	must(t, os.MkdirAll(dir, 0700))
	raw, _ := json.MarshalIndent(trials, "", "  ")
	must(t, os.WriteFile(filepath.Join(dir, "exchange-pairs.json"), raw, 0600))
	t.Log(fmt.Sprintf("16 paired hands, %d exchange flows, no play-strength comparison", len(trials)))
}
