package guandan

import "sort"

// Frozen first usable Guandan policy; intentionally independent of candidate enumeration.
func baselineBotMove(g *Game, seat int) ([]int, string) {
	hand := append([]Card(nil), g.Hands[seat]...)
	sort.Slice(hand, func(i, j int) bool { return hand[i].ID < hand[j].ID })
	var best []int
	key := ""
	var bestPattern Pattern
	consider := func(cards []Card) {
		for _, p := range Patterns(cards, g.Level) {
			if g.Last != nil && !Beats(p, *g.Last.Pattern, g.Level) {
				continue
			}
			if best == nil || (g.Last == nil && len(cards) > len(best)) ||
				(len(cards) == len(best) && Beats(bestPattern, p, g.Level)) ||
				(g.Last != nil && tier(p) < tier(bestPattern)) {
				best = nil
				for _, c := range cards {
					best = append(best, c.ID)
				}
				key = p.Key
				bestPattern = p
			}
		}
	}
	for _, c := range hand {
		consider([]Card{c})
	}
	// Natural cards first, then fill non-joker deficits with heart level cards.
	template := func(want map[int]int, suit string) {
		cards := []Card{}
		wilds := []Card{}
		for _, c := range hand {
			if wild(c, g.Level) {
				wilds = append(wilds, c)
			}
		}
		missing := 0
		for rank := 2; rank <= 16; rank++ {
			need := want[rank]
			for _, c := range hand {
				if need > 0 && !wild(c, g.Level) && c.Rank == rank && (suit == "" || c.Suit == suit) {
					cards = append(cards, c)
					need--
				}
			}
			if need > 0 && rank >= 15 {
				return
			}
			missing += need
		}
		if missing > len(wilds) {
			return
		}
		cards = append(cards, wilds[:missing]...)
		consider(cards)
	}
	for rank := 2; rank <= 16; rank++ {
		for n := 2; n <= 10; n++ {
			template(map[int]int{rank: n}, "")
		}
	}
	template(map[int]int{15: 2, 16: 2}, "")
	for a := 2; a <= 14; a++ {
		for b := 2; b <= 16; b++ {
			if a != b {
				template(map[int]int{a: 3, b: 2}, "")
			}
		}
	}
	for _, run := range [][2]int{{5, 1}, {3, 2}, {2, 3}} {
		for low := 1; low+run[0]-1 <= 14; low++ {
			want := map[int]int{}
			for rank := low; rank < low+run[0]; rank++ {
				actual := rank
				if actual == 1 {
					actual = 14
				}
				want[actual] = run[1]
			}
			template(want, "")
			if run[1] == 1 {
				for _, suit := range []string{"S", "H", "C", "D"} {
					template(want, suit)
				}
			}
		}
	}
	return best, key
}
