package guandan

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
	"time"
)

func TestStrategicTeamPlay(t *testing.T) {
	makeGame := func(ranks [4][]int) Game {
		g := NewGame()
		g.Phase = "play"
		g.Turn = 0
		id := 0
		for seat, rs := range ranks {
			for _, rank := range rs {
				g.Hands[seat] = append(g.Hands[seat], Card{id, "S", rank})
				id++
			}
		}
		return g
	}
	t.Run("let safe partner keep lead", func(t *testing.T) {
		g := makeGame([4][]int{{3, 14, 14}, {5, 6}, {4}, {7, 8}})
		g.Last = &Move{Pattern: &Pattern{Kind: "pair", Rank: 12, Size: 2}}
		g.LastSeat = 2
		g.Passes = 1
		ids, _ := botMove(&g, 0)
		if len(ids) != 0 {
			t.Fatalf("overtook safe partner: %v", ids)
		}
	})
	t.Run("feed partner instead of solo running", func(t *testing.T) {
		g := makeGame([4][]int{{3, 8, 8}, {9, 9}, {10}, {13, 13}})
		ids, _ := botMove(&g, 0)
		cards, err := g.Cards(0, ids)
		must(t, err)
		if len(cards) != 1 || cards[0].Rank >= 10 {
			t.Fatalf("did not feed partner: %v", cards)
		}
	})
	t.Run("stop opponent one card finish", func(t *testing.T) {
		g := makeGame([4][]int{{3, 10}, {9}, {5, 5}, {7, 8}})
		g.Last = &Move{Pattern: &Pattern{Kind: "single", Rank: 6, Size: 1}}
		g.LastSeat = 3
		ids, _ := botMove(&g, 0)
		cards, err := g.Cards(0, ids)
		must(t, err)
		if len(cards) != 1 || cards[0].Rank != 10 {
			t.Fatalf("allowed immediate enemy finish: %v", cards)
		}
	})
}

type strategyTraceMove struct {
	Seat   int
	IDs    []int
	Key    string
	Policy string
	MS     float64
}
type strategyLeg struct {
	CandidateTeam int
	Net           int
	Finish        []int
	Over          bool
	Moves         []strategyTraceMove
}
type strategyPair struct {
	Seed    int64
	Initial Game
	Legs    []strategyLeg
}

func evalInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return v
	}
	return def
}

func TestEndgameBudgetAndDecisionIsolation(t *testing.T) {
	g := NewGame()
	g.Phase = "play"
	g.Turn = 0
	g.Hands = [4][]Card{{{0, "S", 3}, {1, "H", 10}}, {{2, "S", 9}}, {{3, "S", 5}, {4, "H", 5}}, {{5, "S", 7}, {6, "H", 8}}}
	before := string(mustJSON(g))
	s := newBotSearch(&g, 0, roomBotConfig)
	if _, solved := s.solveEndgame(&g, 1); solved {
		t.Fatal("treated exhausted search as solved")
	}
	s = newBotSearch(&g, 0, roomBotConfig)
	if _, solved := s.solveEndgame(&g, 3000); !solved {
		t.Fatal("small ending did not complete")
	}
	botMove(&g, 0)
	if before != string(mustJSON(g)) {
		t.Fatal("search changed live state")
	}
}

func TestStrategyEvaluation(t *testing.T) {
	dir := os.Getenv("GUANDAN_STRATEGY_DIR")
	if dir == "" {
		t.Skip("explicit paired experiment only")
	}
	count := evalInt("GUANDAN_PAIRS", 16)
	seedStart := int64(evalInt("GUANDAN_SEED", 202611292000))
	config := roomBotConfig
	config.Rollouts = evalInt("GUANDAN_ROLLOUTS", config.Rollouts)
	config.Depth = evalInt("GUANDAN_DEPTH", config.Depth)
	config.Beam = evalInt("GUANDAN_BEAM", config.Beam)
	config.RootBeam = evalInt("GUANDAN_ROOT_BEAM", config.RootBeam)
	config.Nodes = evalInt("GUANDAN_NODES", config.Nodes)
	calibrate := os.Getenv("GUANDAN_SAME_POLICY") == "1"
	must(t, os.MkdirAll(dir, 0700))
	manifest := map[string]any{"pairs": count, "seedStart": seedStart, "config": config, "samePolicy": calibrate, "metric": "signed uncapped 3/2/1 awarded levels from finish order, A completion recorded separately"}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	must(t, os.WriteFile(filepath.Join(dir, "config.json"), raw, 0600))
	pairs := []strategyPair{}
	for i := 0; i < count; i++ {
		seed := seedStart + int64(i)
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
		for seat := 0; seat < 4; seat++ {
			initial.Hands[seat] = append([]Card(nil), deck[seat*27:(seat+1)*27]...)
		}
		p := strategyPair{Seed: seed, Initial: initial}
		for side := 0; side < 2; side++ {
			var g Game
			must(t, json.Unmarshal(mustJSON(initial), &g))
			leg := strategyLeg{CandidateTeam: side}
			for step := 0; g.Phase == "play"; step++ {
				if step > 1000 {
					t.Fatalf("seed %d side %d stalled", seed, side)
				}
				seat := g.Turn
				policy := "baseline"
				start := time.Now()
				var ids []int
				var key string
				if seat%2 == side && !calibrate {
					ids, key = strategicMove(&g, seat, config)
					policy = "candidate"
				} else {
					ids, key = baselineBotMove(&g, seat)
				}
				ms := float64(time.Since(start).Nanoseconds()) / 1e6
				leg.Moves = append(leg.Moves, strategyTraceMove{seat, ids, key, policy, ms})
				var err error
				if len(ids) == 0 {
					err = g.Pass(seat)
				} else {
					err = g.Play(seat, ids, key)
				}
				if err != nil {
					raw, _ := json.Marshal(leg)
					_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("failure-%d-%d.json", seed, side)), raw, 0600)
					t.Fatalf("seed %d side %d: %v", seed, side, err)
				}
			}
			leg.Finish = append([]int(nil), g.Finish...)
			leg.Over = g.Phase == "over"
			leg.Net = finishDelta(&g)
			if g.Finish[0]%2 != side {
				leg.Net = -leg.Net
			}
			// Verify every trace through the same authoritative rules a second time.
			var replay Game
			must(t, json.Unmarshal(mustJSON(initial), &replay))
			for _, move := range leg.Moves {
				if len(move.IDs) == 0 {
					must(t, replay.Pass(move.Seat))
				} else {
					must(t, replay.Play(move.Seat, move.IDs, move.Key))
				}
			}
			if string(mustJSON(replay.Finish)) != string(mustJSON(leg.Finish)) {
				t.Fatal("replay divergence")
			}
			p.Legs = append(p.Legs, leg)
		}
		pairs = append(pairs, p)
		raw, _ := json.MarshalIndent(pairs, "", "  ")
		must(t, os.WriteFile(filepath.Join(dir, "pairs.json"), raw, 0600))
		t.Logf("seed=%d nets=%d,%d", seed, p.Legs[0].Net, p.Legs[1].Net)
	}
}
