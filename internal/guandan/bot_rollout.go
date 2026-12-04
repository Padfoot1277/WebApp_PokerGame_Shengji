package guandan

import (
	"math"
	"math/bits"
)

// One cooperative and one simple opponent model guard against a line that only
// works when all four seats play exactly as the current heuristic expects.
func (s *botSearch) rollout(g Game, model int) float64 {
	for step := 0; step < 200 && g.Phase == "play"; step++ {
		o := s.rolloutPick(&g, model == 1 && g.Turn%2 != s.team)
		g = simulateBot(&g, o)
	}
	if g.Phase != "play" {
		value := float64(finishDelta(&g)) * 1000
		if g.Phase == "over" {
			value += 2000
		}
		if g.Finish[0]%2 != s.team {
			value = -value
		}
		return value
	}
	return s.evaluate(&g) / 50
}

func (s *botSearch) rolloutPick(g *Game, simple bool) botOption {
	seat := g.Turn
	mate := (seat + 2) % 4
	choices := s.moves(g, seat)
	for _, o := range choices {
		if !simple && len(o.IDs) == len(g.Hands[seat]) && (g.Last == nil || Beats(o.Pattern, *g.Last.Pattern, g.Level)) {
			return o
		}
	}
	var best botOption
	value := math.Inf(-1)
	if g.Last != nil {
		value = -s.handCost(g, seat, s.mask(g, seat))*120 + 12*float64(bits.OnesCount32(s.mask(g, seat)&s.wildcards[seat]))
		if g.LastSeat%2 == seat%2 {
			value += 100
		}
	}
	for _, o := range choices {
		if g.Last != nil && !Beats(o.Pattern, *g.Last.Pattern, g.Level) {
			continue
		}
		if simple {
			if len(best.IDs) == 0 || (g.Last == nil && len(o.IDs) > len(best.IDs)) ||
				(len(o.IDs) == len(best.IDs) && Beats(best.Pattern, o.Pattern, g.Level)) ||
				(g.Last != nil && tier(o.Pattern) < tier(best.Pattern)) {
				best = o
			}
			continue
		}

		mask := s.mask(g, seat)
		for _, id := range o.IDs {
			mask &^= 1 << s.index[seat][id]
		}
		score := -s.handCost(g, seat, mask)*120 + float64(len(o.IDs))*3
		score += 12 * float64(bits.OnesCount32(mask&s.wildcards[seat]))
		enemyCan := false
		enemyFinish := false
		mateFinish := false
		for i := 0; i < 4; i++ {
			if i == seat || len(g.Hands[i]) == 0 {
				continue
			}
			for _, answer := range s.moves(g, i) {
				if !Beats(answer.Pattern, o.Pattern, g.Level) {
					continue
				}
				if i%2 != seat%2 {
					enemyCan = true
					if len(answer.IDs) == len(g.Hands[i]) {
						enemyFinish = true
					}
				}
				if i == mate && len(answer.IDs) == len(g.Hands[i]) {
					mateFinish = true
				}
			}
		}
		if !enemyCan {
			score += 75
		}
		if mateFinish {
			score += 650
		}
		if enemyFinish {
			score -= 1000
		}
		if tier(o.Pattern) > 0 && g.Last != nil && tier(*g.Last.Pattern) == 0 {
			score -= 35
		}
		if g.Last != nil && g.LastSeat%2 == seat%2 {
			score -= 80
		}
		if score > value {
			value = score
			best = o
		}
	}
	return best
}
