package guandan

import (
	"fmt"
	"sort"
)

// Rank uses natural order: 2..14 (A), 15 (small joker), 16 (big joker).
type Card struct {
	ID   int    `json:"id"`
	Suit string `json:"suit"`
	Rank int    `json:"rank"`
}

type Pattern struct {
	Kind  string `json:"kind"`
	Rank  int    `json:"rank"`
	Size  int    `json:"size"`
	Key   string `json:"key"`
	Label string `json:"label"`
}

func rankName(rank int) string {
	if rank >= 11 && rank <= 16 {
		return []string{"J", "Q", "K", "A", "小王", "大王"}[rank-11]
	}
	return fmt.Sprint(rank)
}

func power(rank, level int) int {
	if rank >= 15 {
		return rank + 3
	}
	if rank == level {
		return 17
	}
	return rank
}

func wild(c Card, level int) bool { return c.Suit == "H" && c.Rank == level }

func tier(p Pattern) int {
	if p.Kind == "kings" {
		return 100
	}
	if p.Kind == "bomb" {
		if p.Size >= 6 {
			return 10 + p.Size
		}
		return p.Size
	}
	if p.Kind == "flush" {
		return 6
	}
	return 0
}

func Beats(a, b Pattern, level int) bool {
	ta, tb := tier(a), tier(b)
	if ta != tb {
		return ta > tb
	}
	if ta == 100 {
		return false
	}
	if ta == 0 && (a.Kind != b.Kind || a.Size != b.Size) {
		return false
	}
	if a.Kind == "straight" || a.Kind == "flush" || a.Kind == "pairs" || a.Kind == "triples" {
		return a.Rank > b.Rank
	}
	return power(a.Rank, level) > power(b.Rank, level)
}

// Patterns matches templates against real cards, filling deficits with at most
// two heart level cards. A wildcard can never stand for a joker.
func Patterns(cards []Card, level int) []Pattern {
	n := len(cards)
	if n == 0 || n > 10 {
		return nil
	}
	counts := map[int]int{}
	w := 0
	seenIDs := map[int]bool{}
	for _, c := range cards {
		if seenIDs[c.ID] {
			return nil
		}
		seenIDs[c.ID] = true
		if wild(c, level) {
			w++
		} else {
			counts[c.Rank]++
		}
	}
	result := []Pattern{}
	add := func(kind string, rank int, label string) {
		result = append(result, Pattern{kind, rank, n, fmt.Sprintf("%s:%d", kind, rank), label})
	}
	fits := func(want map[int]int) bool {
		missing := 0
		for r, c := range counts {
			if c > want[r] {
				return false
			}
		}
		for r, c := range want {
			d := c - counts[r]
			if d > 0 && r >= 15 {
				return false
			}
			missing += d
		}
		return missing == w
	}
	if n == 1 {
		add("single", cards[0].Rank, "单张 "+rankName(cards[0].Rank))
		return result
	}
	if n == 4 && counts[15] == 2 && counts[16] == 2 {
		add("kings", 16, "四王炸")
	}
	for r := 2; r <= 16; r++ {
		if !fits(map[int]int{r: n}) {
			continue
		}
		switch {
		case n == 2:
			add("pair", r, "对子 "+rankName(r))
		case n == 3:
			add("triple", r, "三张 "+rankName(r))
		case n >= 4 && r < 15:
			add("bomb", r, fmt.Sprintf("%d张炸弹 %s", n, rankName(r)))
		}
	}
	if n == 5 {
		for r := 2; r <= 14; r++ {
			for p := 2; p <= 16; p++ {
				if r != p && fits(map[int]int{r: 3, p: 2}) {
					add("full", r, "三带二 "+rankName(r))
					break
				}
			}
		}
	}
	for _, run := range []struct {
		kind           string
		length, copies int
		label          string
	}{
		{"straight", 5, 1, "顺子"}, {"pairs", 3, 2, "三连对"}, {"triples", 2, 3, "钢板"},
	} {
		if n != run.length*run.copies {
			continue
		}
		for low := 1; low+run.length-1 <= 14; low++ {
			want := map[int]int{}
			for r := low; r < low+run.length; r++ {
				actual := r
				if r == 1 {
					actual = 14
				}
				want[actual] = run.copies
			}
			if !fits(want) {
				continue
			}
			high := low + run.length - 1
			add(run.kind, high, run.label+" · "+rankName(high)+"大")
			if run.kind == "straight" {
				suit := ""
				same := true
				for _, c := range cards {
					if wild(c, level) {
						continue
					}
					if suit != "" && suit != c.Suit {
						same = false
					}
					suit = c.Suit
				}
				if same {
					add("flush", high, "同花顺 · "+rankName(high)+"大")
				}
			}
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if tier(a) != tier(b) {
			return tier(a) > tier(b)
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return Beats(a, b, level)
	})
	return result
}
