package guandan

import (
	"math"
	"testing"
)

func TestWildStraightLeavesWinningBomb(t *testing.T) {
	g := NewGame()
	g.Phase, g.Turn = "play", 0
	g.Hands = [4][]Card{
		{{0, "S", 7}, {1, "C", 7}, {2, "D", 7}, {3, "S", 7}, {4, "S", 6}, {5, "D", 8}, {6, "C", 9}, {7, "S", 10}, {8, "H", 2}},
		{{9, "S", 8}, {10, "D", 12}, {11, "H", 13}, {12, "H", 2}, {13, "S", 13}},
		{{14, "S", 12}, {15, "D", 13}, {16, "C", 12}, {17, "D", 11}, {18, "S", 11}},
		{{19, "D", 6}, {20, "H", 4}, {21, "C", 2}, {22, "H", 11}, {23, "S", 5}},
	}
	play := func() {
		t.Helper()
		ids, key := botMove(&g, 0)
		must(t, g.Play(0, ids, key))
	}
	play()
	if g.Last.Pattern.Key != "straight:10" || len(g.Hands[0]) != 4 {
		t.Fatalf("expected ten-high straight and four sevens, played %+v", g.Last)
	}
	for _, c := range g.Hands[0] {
		if c.Rank != 7 {
			t.Fatalf("broke the bomb: %v", g.Hands[0])
		}
	}
	for seat := 1; seat <= 3; seat++ {
		must(t, g.Pass(seat))
	}
	play()
	if len(g.Finish) != 1 || g.Finish[0] != 0 {
		t.Fatal(g.Finish)
	}
}

func TestPartitionUsesBothHeartLevelCards(t *testing.T) {
	g := NewGame()
	g.Hands[0] = []Card{{1, "H", 2}, {2, "H", 2}, {3, "S", 5}, {4, "C", 5}, {5, "D", 5}, {6, "S", 11}, {7, "C", 11}, {8, "D", 11}}
	s := newBotSearch(&g, 0, roomBotConfig)
	if cost := s.handCost(&g, 0, s.mask(&g, 0)); math.Abs(cost-1.4) > 1e-9 {
		t.Fatalf("expected two separate four-card bombs, cost %v", cost)
	}
}

func TestTwoPlayExitRespectsOpposingBomb(t *testing.T) {
	g := NewGame()
	g.Phase, g.Turn = "play", 0
	g.Hands = [4][]Card{
		{{0, "S", 7}, {1, "C", 7}, {2, "D", 7}, {3, "S", 7}, {4, "S", 6}, {5, "D", 8}, {6, "C", 9}, {7, "S", 10}, {8, "H", 2}},
		{{9, "S", 12}, {10, "C", 12}, {11, "D", 12}, {12, "H", 12}, {13, "S", 12}, {14, "C", 12}},
		{{15, "S", 3}}, {{16, "D", 3}},
	}
	s := newBotSearch(&g, 0, roomBotConfig)
	if o, ok := s.twoPlayExit(&g, 0); ok {
		t.Fatalf("six-card bomb can beat %v", o)
	}
}
