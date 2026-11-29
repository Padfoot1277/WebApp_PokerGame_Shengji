package guandan

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestBotLegalTemplatesAndPass(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		cards []Card
	}{
		{"full", []Card{{1, "S", 3}, {2, "C", 3}, {3, "D", 3}, {4, "S", 4}, {5, "D", 4}}},
		{"straight", []Card{{1, "S", 14}, {2, "C", 2}, {3, "D", 3}, {4, "S", 4}, {5, "D", 5}}},
		{"flush", []Card{{1, "S", 3}, {2, "S", 4}, {3, "S", 5}, {4, "S", 6}, {5, "H", 2}}},
		{"pairs", []Card{{1, "S", 3}, {2, "C", 3}, {3, "D", 4}, {4, "S", 4}, {5, "D", 5}, {6, "C", 5}}},
		{"triples", []Card{{1, "S", 3}, {2, "C", 3}, {3, "D", 3}, {4, "S", 4}, {5, "D", 4}, {6, "C", 4}}},
		{"kings", []Card{{1, "SJ", 15}, {2, "SJ", 15}, {3, "BJ", 16}, {4, "BJ", 16}}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			g := NewGame()
			g.Phase = "play"
			g.Turn = 0
			g.Hands[0] = tc.cards
			if tc.kind == "flush" {
				g.Last = &Move{Pattern: &Pattern{Kind: "bomb", Size: 5, Rank: 3}}
			}
			ids, key := botMove(&g, 0)
			if len(ids) != len(tc.cards) {
				t.Fatalf("did not play complete template %v", ids)
			}
			must(t, g.Play(0, ids, key))
			if g.Last.Pattern.Kind != tc.kind {
				t.Fatalf("got %s", g.Last.Pattern.Kind)
			}
		})
	}
	g := NewGame()
	g.Phase = "play"
	g.Turn = 0
	g.Hands[0] = []Card{{1, "S", 3}}
	g.Last = &Move{Pattern: &Pattern{Kind: "kings", Size: 4, Rank: 16}}
	g.LastSeat = 1
	g.Hands[1] = []Card{{2, "S", 4}}
	g.Hands[2] = []Card{{3, "S", 5}}
	g.Hands[3] = []Card{{4, "S", 6}}
	ids, _ := botMove(&g, 0)
	if len(ids) != 0 {
		t.Fatal("cannot beat kings")
	}
	must(t, g.Pass(0))
}

func TestRecordPhysicalCardsAndPrivacy(t *testing.T) {
	g := NewGame()
	g.Phase = "play"
	g.RecordEnabled = true
	g.Hands[1] = []Card{{98, "S", 14}}
	g.Played = []Card{{1, "H", 2}, {2, "BJ", 16}}
	c := recordCounts(&g)
	if c[0] != 7 || c[14] != 1 || c[12] != 8 {
		t.Fatal(c)
	}
	g.Hands[1] = nil
	if string(mustJSON(c)) != string(mustJSON(recordCounts(&g))) {
		t.Fatal("record depends on private hands")
	}
	g.RecordEnabled = false
	if recordCounts(&g) != nil {
		t.Fatal("disabled record exposed")
	}
}

func TestBotReturnsAndPreparesNextRound(t *testing.T) {
	for _, hand := range [][]Card{
		{{1, "S", 3}, {2, "D", 10}, {3, "S", 14}},
		{{1, "S", 11}, {2, "D", 12}, {3, "BJ", 16}},
	} {
		g := NewGame()
		g.Phase = "return"
		g.Hands[0] = hand
		g.Seats[0] = Seat{UID: "bot", IsBot: true}
		g.Tributes = []Tribute{{To: 0, From: 1}}
		r := &room{savedRoom: savedRoom{Game: g}}
		must(t, r.botStep())
		if r.Game.Phase != "play" || r.Game.Tributes[0].Returned.ID != 1 {
			t.Fatal("bot return failed")
		}
	}
	r := &room{savedRoom: savedRoom{Game: NewGame()}}
	r.Game.Phase = "settle"
	r.Game.Seats[0] = Seat{IsBot: true}
	must(t, r.botStep())
	if !r.Game.Seats[0].Ready {
		t.Fatal("bot did not prepare")
	}
}

func TestBotsSettingsPersistenceAndPause(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	c := &testClient{uid: "human", room: "bots"}
	m.OnConnect(c)
	m.OnMessage(c, "room.sit", []byte(`{"seat":0}`), "sit")
	for _, id := range []string{"a", "b", "c"} {
		m.OnMessage(c, "room.add_bot", []byte(`{}`), id)
		if !c.lastAck(t).OK {
			t.Fatal(c.lastAck(t))
		}
	}
	m.OnMessage(c, "room.set_record", []byte(`{"recordEnabled":true}`), "rec")
	m.OnMessage(c, "game.ready", []byte(`{}`), "ready")
	m.OnMessage(c, "game.start", []byte(`{}`), "start")
	if !c.lastAck(t).OK {
		t.Fatal(c.lastAck(t))
	}
	m.OnDisconnect(c)
	m.mu.Lock()
	r := m.rooms[c.room]
	if r.botNeeded() {
		t.Fatal("bots run without seated humans")
	}
	m.mu.Unlock()
	next := NewManager()
	next.OnConnect(c)
	next.OnDisconnect(c)
	next.mu.Lock()
	defer next.mu.Unlock()
	r = next.rooms[c.room]
	if !r.Game.RecordEnabled || !r.Game.Seats[1].IsBot || len(r.Game.Hands[1]) != 27 {
		t.Fatal("lost saved game")
	}
}

// Explicit one-shot calibration for this first implementation: no old Guandan
// bot exists. Same-policy teams swap sides; this is not a strength comparison.
func TestBotCalibration(t *testing.T) {
	dir := os.Getenv("GUANDAN_EVAL_DIR")
	if dir == "" {
		t.Skip("explicit calibration only")
	}
	type leg struct {
		Initial    Game
		Moves      []any
		Net        int
		DecisionMS []float64
	}
	type pair struct {
		Seed int64
		Legs []leg
	}
	all := []pair{}
	for i := 0; i < 18; i++ { // 2 tool smoke pairs + one 16-pair batch; 36 small games.
		seed := int64(202611290100 + i)
		rng := rand.New(rand.NewSource(seed))
		initial := NewGame()
		must(t, initial.Deal())
		deck := []Card{}
		for _, h := range initial.Hands {
			deck = append(deck, h...)
		}
		sort.Slice(deck, func(a, b int) bool { return deck[a].ID < deck[b].ID })
		rng.Shuffle(len(deck), func(a, b int) { deck[a], deck[b] = deck[b], deck[a] })
		initial.Level = 2 + i%13
		initial.Levels = [2]int{initial.Level, initial.Level}
		initial.PlayingTeam = i % 2
		initial.Turn = rng.Intn(4)
		for s := 0; s < 4; s++ {
			initial.Hands[s] = append([]Card(nil), deck[s*27:(s+1)*27]...)
		}
		p := pair{Seed: seed}
		for side := 0; side < 2; side++ {
			var g Game
			must(t, json.Unmarshal(mustJSON(initial), &g))
			l := leg{Initial: initial}
			for step := 0; g.Phase == "play"; step++ {
				if step > 1000 {
					t.Fatal("stalled", seed, side)
				}
				seat := g.Turn
				start := time.Now()
				ids, key := botMove(&g, seat)
				l.DecisionMS = append(l.DecisionMS, float64(time.Since(start).Microseconds())/1000)
				l.Moves = append(l.Moves, map[string]any{"seat": seat, "ids": ids, "key": key})
				if len(ids) == 0 {
					must(t, g.Pass(seat))
				} else {
					must(t, g.Play(seat, ids, key))
				}
			}
			if len(g.Finish) != 4 {
				t.Fatal("incomplete", seed)
			}
			delta := g.Levels[g.Finish[0]%2] - initial.Level
			if g.Finish[0]%2 != side {
				delta = -delta
			}
			l.Net = delta
			p.Legs = append(p.Legs, l)
		}
		all = append(all, p)
	}
	must(t, os.MkdirAll(dir, 0700))
	raw, _ := json.MarshalIndent(all, "", "  ")
	must(t, os.WriteFile(filepath.Join(dir, "calibration-replay.json"), raw, 0600))
}
