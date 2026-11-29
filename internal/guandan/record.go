package guandan

// Counts are derived exclusively from publicly played physical cards, including
// wildcards at their original rank. Never inspect another player's hand.
func recordCounts(g *Game) []int {
	if !g.RecordEnabled || g.Phase == "lobby" {
		return nil
	}
	counts := make([]int, 15)
	for i := range counts {
		counts[i] = 8
		if i >= 13 {
			counts[i] = 2
		}
	}
	seen := map[int]bool{}
	for _, c := range g.Played {
		if !seen[c.ID] && c.Rank >= 2 && c.Rank <= 16 {
			counts[c.Rank-2]--
			seen[c.ID] = true
		}
	}
	return counts
}
