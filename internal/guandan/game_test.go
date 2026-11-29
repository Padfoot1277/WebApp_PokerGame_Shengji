package guandan

import (
	"fmt"
	"testing"
)

func cards(ranks ...int) []Card {
	result := []Card{}
	for i, r := range ranks {
		suit := []string{"S", "H", "D", "C"}[i%4]
		if r == 15 {
			suit = "SJ"
		}
		if r == 16 {
			suit = "BJ"
		}
		result = append(result, Card{i, suit, r})
	}
	return result
}
func has(cards []Card, level int, key string) bool {
	for _, p := range Patterns(cards, level) {
		if p.Key == key {
			return true
		}
	}
	return false
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAutomaticPlayChoosesHighestWildcardInterpretation(t *testing.T) {
	for _, tc := range []struct {
		name string
		hand []Card
		kind string
		rank int
	}{
		{"highest straight", []Card{{0, "S", 3}, {1, "D", 4}, {2, "C", 5}, {3, "S", 6}, {4, "H", 2}}, "straight", 7},
		{"flush beats ordinary straight", []Card{{0, "S", 3}, {1, "S", 4}, {2, "S", 5}, {3, "S", 6}, {4, "H", 2}}, "flush", 7},
		{"bomb beats full house", []Card{{0, "S", 9}, {1, "D", 9}, {2, "C", 9}, {3, "H", 2}, {4, "H", 2}}, "bomb", 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGame()
			g.Phase = "play"
			g.Turn = 0
			g.Hands[0] = tc.hand
			ids := []int{}
			for _, c := range tc.hand {
				ids = append(ids, c.ID)
			}
			must(t, g.Play(0, ids, ""))
			if g.Last.Pattern.Kind != tc.kind || g.Last.Pattern.Rank != tc.rank {
				t.Fatalf("automatic pattern: %+v", g.Last.Pattern)
			}
		})
	}
}

func TestPatterns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ranks []int
		key   string
		valid bool
	}{
		{"pair", []int{8, 8}, "pair:8", true},
		{"triple", []int{9, 9, 9}, "triple:9", true},
		{"full house", []int{8, 8, 8, 12, 12}, "full:8", true},
		{"straight", []int{4, 5, 6, 7, 8}, "straight:8", true},
		{"low ace", []int{14, 2, 3, 4, 5}, "straight:5", true},
		{"high ace", []int{10, 11, 12, 13, 14}, "straight:14", true},
		{"wrapped ace", []int{12, 13, 14, 2, 3}, "straight:3", false},
		{"long straight", []int{3, 4, 5, 6, 7, 8}, "straight:8", false},
		{"pairs", []int{4, 4, 5, 5, 6, 6}, "pairs:6", true},
		{"low ace pairs", []int{14, 14, 2, 2, 3, 3}, "pairs:3", true},
		{"steel", []int{4, 4, 4, 5, 5, 5}, "triples:5", true},
		{"bomb", []int{8, 8, 8, 8}, "bomb:8", true},
		{"four kings", []int{15, 15, 16, 16}, "kings:16", true},
		{"mixed jokers", []int{15, 16}, "pair:16", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if has(cards(tc.ranks...), 7, tc.key) != tc.valid {
				t.Fatalf("patterns: %+v", Patterns(cards(tc.ranks...), 7))
			}
		})
	}
	flush := []Card{{0, "C", 7}, {1, "C", 8}, {2, "H", 5}, {3, "C", 10}, {4, "C", 11}}
	if !has(flush, 5, "flush:11") {
		t.Fatal("wildcard must fill suit as well as rank")
	}
	flush[3].Suit = "D"
	if has(flush, 5, "flush:11") {
		t.Fatal("mixed suit flush")
	}
	if !has([]Card{{0, "H", 5}, {1, "S", 9}}, 5, "pair:9") {
		t.Fatal("wild pair")
	}
	if has([]Card{{0, "H", 5}, {1, "SJ", 15}}, 5, "pair:15") {
		t.Fatal("wildcard joker")
	}
	if !has([]Card{{0, "H", 5}}, 5, "single:5") {
		t.Fatal("single wild retains rank")
	}
	if !has([]Card{{0, "H", 5}, {1, "H", 5}, {2, "S", 8}, {3, "D", 8}}, 5, "bomb:8") {
		t.Fatal("two wild bomb")
	}
	if Patterns([]Card{{0, "H", 5}, {0, "H", 5}}, 5) != nil {
		t.Fatal("duplicate id accepted")
	}
}

func TestBombHierarchyAndNaturalRuns(t *testing.T) {
	ordered := []Pattern{{Kind: "single", Rank: 16, Size: 1}, {Kind: "bomb", Rank: 14, Size: 4}, {Kind: "bomb", Rank: 2, Size: 5}, {Kind: "flush", Rank: 14, Size: 5}, {Kind: "bomb", Rank: 2, Size: 6}, {Kind: "bomb", Rank: 2, Size: 10}, {Kind: "kings", Rank: 16, Size: 4}}
	for i := range ordered {
		for j := range ordered {
			if Beats(ordered[i], ordered[j], 5) != (i > j) {
				t.Fatalf("hierarchy %d vs %d", i, j)
			}
		}
	}
	if !Beats(Pattern{Kind: "pair", Rank: 5, Size: 2}, Pattern{Kind: "pair", Rank: 14, Size: 2}, 5) {
		t.Fatal("level pair")
	}
	if Beats(Pattern{Kind: "pairs", Rank: 5, Size: 6}, Pattern{Kind: "pairs", Rank: 6, Size: 6}, 5) {
		t.Fatal("run must use natural order")
	}
	if Beats(Pattern{Kind: "pair", Rank: 14, Size: 2}, Pattern{Kind: "single", Rank: 2, Size: 1}, 5) {
		t.Fatal("different ordinary types")
	}
}

func fixture() Game {
	g := NewGame()
	g.Phase = "play"
	g.Level = 2
	g.Turn = 0
	for s := 0; s < 4; s++ {
		g.Seats[s] = Seat{UID: fmt.Sprint(s), Name: fmt.Sprint(s)}
		g.Hands[s] = []Card{{s * 10, "S", 3 + s}, {s*10 + 1, "C", 10 + s}}
	}
	return g
}
func TestPassAllowsLaterPlayAndResetsOnlyAfterAllPass(t *testing.T) {
	g := fixture()
	must(t, g.Play(0, []int{0}, ""))
	must(t, g.Pass(1))
	must(t, g.Play(2, []int{20}, ""))
	must(t, g.Pass(3))
	must(t, g.Pass(0))
	if g.Turn != 1 || g.Last == nil {
		t.Fatal("trick ended prematurely")
	}
	// Seat 1 passed earlier, but may now cover seat 2 with its J.
	must(t, g.Play(1, []int{11}, ""))
	must(t, g.Pass(2))
	must(t, g.Pass(3))
	must(t, g.Pass(0))
	if g.Turn != 1 || g.Last != nil {
		t.Fatal("winner did not regain lead")
	}
	if g.Pass(1) == nil {
		t.Fatal("leader may not pass")
	}
	if g.Play(0, []int{1}, "") == nil {
		t.Fatal("out of turn")
	}
}
func TestFinishAndPartnerLead(t *testing.T) {
	g := fixture()
	g.Hands[0] = g.Hands[0][:1]
	must(t, g.Play(0, []int{0}, ""))
	must(t, g.Pass(1))
	must(t, g.Pass(2))
	must(t, g.Pass(3))
	if g.Turn != 2 || g.Last != nil || len(g.Finish) != 1 {
		t.Fatal("partner should borrow lead")
	}
	g.Hands[2] = g.Hands[2][:1]
	must(t, g.Play(2, []int{20}, ""))
	if g.Phase != "settle" || g.Levels[0] != 5 || len(g.Finish) != 4 {
		t.Fatalf("double down: %+v", g)
	}
}
func TestUpgradeAndPassAce(t *testing.T) {
	for _, tc := range []struct {
		finish []int
		delta  int
	}{{[]int{0, 2, 1, 3}, 3}, {[]int{0, 1, 2, 3}, 2}, {[]int{0, 1, 3, 2}, 1}} {
		g := NewGame()
		g.Finish = tc.finish
		g.settle()
		if g.Levels[0] != 2+tc.delta {
			t.Fatal("wrong upgrade")
		}
	}
	for _, tc := range []struct {
		level, playing int
		finish         []int
		over           bool
	}{{14, 0, []int{0, 1, 2, 3}, true}, {14, 0, []int{0, 1, 3, 2}, false}, {13, 0, []int{0, 2, 1, 3}, false}, {14, 1, []int{0, 2, 1, 3}, false}} {
		g := NewGame()
		g.Levels[0] = 14
		g.Level = tc.level
		g.PlayingTeam = tc.playing
		g.Finish = tc.finish
		g.settle()
		if (g.Phase == "over") != tc.over {
			t.Fatalf("ace condition %+v", tc)
		}
	}
}

func TestTributesAndSimultaneousReturns(t *testing.T) {
	g := fixture()
	g.LastFinish = []int{0, 2, 1, 3}
	g.Hands[1] = []Card{{10, "S", 14}, {11, "D", 3}}
	g.Hands[3] = []Card{{30, "C", 13}, {31, "H", 2}}
	g.setupTribute()
	submitAllTributes(t, &g)
	if g.Phase != "return" || g.Tributes[0].To != 0 || g.Tributes[0].Card.Rank != 14 || g.Tributes[1].Card.Rank != 13 || g.Turn != 1 {
		t.Fatalf("tributes %+v", g.Tributes)
	}
	if g.Return(0, []int{10}) == nil {
		t.Fatal("cannot return ace when small cards exist")
	}
	must(t, g.Return(0, []int{0}))
	if g.Phase != "return" || len(g.Hands[1]) != 1 {
		t.Fatal("early return reveal")
	}
	must(t, g.Return(2, []int{20}))
	if g.Phase != "play" || len(g.Hands[1]) != 2 || len(g.Hands[3]) != 2 {
		t.Fatal("returns not delivered")
	}
	// Equal tributes go to the left-hand opponent, not always the head player.
	g = fixture()
	g.LastFinish = []int{0, 2, 1, 3}
	g.Hands[1][1].Rank = 14
	g.Hands[3][1].Rank = 14
	g.setupTribute()
	submitAllTributes(t, &g)
	for _, tr := range g.Tributes {
		if tr.To != (tr.From+3)%4 {
			t.Fatal("equal tribute direction")
		}
	}
	// Two big jokers split between the two losers also prevent tribute.
	g = fixture()
	g.LastFinish = []int{0, 2, 1, 3}
	g.Hands[1][0] = Card{10, "BJ", 16}
	g.Hands[3][0] = Card{30, "BJ", 16}
	g.setupTribute()
	submitAllTributes(t, &g)
	if len(g.Tributes) != 0 || g.Turn != 0 || g.Phase != "play" {
		t.Fatal("split kings anti-tribute")
	}
	// Single tribute never includes the heart level card.
	g = fixture()
	g.LastFinish = []int{0, 1, 2, 3}
	g.Hands[3] = []Card{{30, "H", 2}, {31, "S", 14}}
	g.setupTribute()
	submitAllTributes(t, &g)
	if g.Tributes[0].Card.ID != 31 {
		t.Fatal("wildcard was tributed")
	}
}

func TestDealAndTwoRoundLifecycle(t *testing.T) {
	g := NewGame()
	for round := 0; round < 2; round++ {
		must(t, g.Deal())
		seen := map[int]bool{}
		for _, h := range g.Hands {
			for _, c := range h {
				if seen[c.ID] {
					t.Fatal("duplicate deal")
				}
				seen[c.ID] = true
			}
		}
		if len(seen) != 108 {
			t.Fatal("missing dealt cards")
		}
		submitAllTributes(t, &g)
		if g.Phase == "return" {
			for _, tr := range append([]Tribute{}, g.Tributes...) {
				min := g.Hands[tr.To][0]
				for _, c := range g.Hands[tr.To] {
					if c.Rank < min.Rank {
						min = c
					}
				}
				must(t, g.Return(tr.To, []int{min.ID}))
			}
		}
		for _, h := range g.Hands {
			if len(h) != 27 {
				t.Fatal("27 cards after return")
			}
		}
		// Scripted transport/rules exercise: only the leader plays a single;
		// everyone else passes. This is not a bot-strength evaluation.
		steps := 0
		for g.Phase == "play" && steps < 500 {
			s := g.Turn
			if g.Last == nil {
				must(t, g.Play(s, []int{g.Hands[s][0].ID}, ""))
			} else {
				must(t, g.Pass(s))
			}
			steps++
		}
		if g.Phase != "settle" || len(g.Finish) != 4 {
			t.Fatalf("round failed to finish after %d actions", steps)
		}
	}
}
