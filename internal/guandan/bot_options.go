package guandan

import "sort"

type botOption struct {
	IDs     []int
	Pattern Pattern
}

func candidateOptions(g *Game, seat int) []botOption {
	hand := append([]Card(nil), g.Hands[seat]...)
	sort.Slice(hand, func(i, j int) bool { return hand[i].ID < hand[j].ID })
	options := []botOption{}
	position := make(map[int]uint, len(hand))
	for j, c := range hand {
		position[c.ID] = uint(j)
	}
	seen := map[uint32]bool{}
	consider := func(cards []Card) {
		if len(cards) == 0 || len(cards) > 10 {
			return
		}
		var mask uint32
		for _, c := range cards {
			mask |= 1 << position[c.ID]
		}
		if seen[mask] {
			return
		}
		seen[mask] = true
		var ids []int
		for _, p := range Patterns(cards, g.Level) {
			if ids == nil {
				ids = make([]int, len(cards))
				for i, c := range cards {
					ids[i] = c.ID
				}
				sort.Ints(ids)
			}
			options = append(options, botOption{IDs: ids, Pattern: p})
		}
	}
	consider(hand)

	for _, c := range hand {
		consider([]Card{c})
	}
	// Index once per hand. Keep a second physical choice when spending a
	// wildcard instead of a natural card leaves a four-of-a-kind intact.
	var natural [17][]Card
	var wilds []Card
	for _, c := range hand {
		if wild(c, g.Level) {
			wilds = append(wilds, c)
		} else {
			natural[c.Rank] = append(natural[c.Rank], c)
		}
	}
	template := func(want map[int]int, suit string) {
		var cards []Card
		missing := 0
		for rank := 2; rank <= 16; rank++ {
			need := want[rank]
			if need == 0 {
				continue
			}
			for _, c := range natural[rank] {
				if suit == "" || c.Suit == suit {
					cards = append(cards, c)
					need--
					if need == 0 {
						break
					}
				}
			}
			missing += need
			if (need > 0 && rank >= 15) || missing > len(wilds) {
				return
			}
		}
		naturalCount := len(cards)
		cards = append(cards, wilds[:missing]...)
		consider(cards)
		if missing == len(wilds) || len(want) == 1 {
			return
		}
		for i := 0; i < naturalCount; i++ {
			card := cards[i]
			// Substitute exactly enough cards to leave a natural bomb.
			rank := card.Rank
			if i > 0 && rank == cards[i-1].Rank {
				continue
			}
			keep := 4 - (len(natural[rank]) - want[rank])
			if len(natural[rank]) < 4 || keep <= 0 || keep > len(wilds)-missing || keep > naturalCount-i {
				continue
			}
			if cards[i+keep-1].Rank != rank {
				continue
			}
			alternative := append([]Card(nil), cards...)
			copy(alternative[i:i+keep], wilds[missing:missing+keep])
			consider(alternative)
		}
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
	return options
}
