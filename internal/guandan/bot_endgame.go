package guandan

import "math"

// In a small ending keep every generated legal move and pass, rather than
// beam-pruning tactical sacrifices. A fixed node cap bounds server work. Only
// a completed search is trusted; an incomplete one returns to rollout policy.
func (s *botSearch) solveEndgame(g *Game, budget int) (botOption, bool) {
	old := s.config
	defer func() { s.config = old }()
	s.config.Beam = 100000
	s.config.RootBeam = 100000
	choices := s.children(g, true)
	nodes := 0
	complete := true
	var visit func(*Game, int, float64, float64) float64
	visit = func(g *Game, depth int, alpha, beta float64) float64 {
		nodes++
		if g.Phase != "play" {
			return s.evaluate(g)
		}
		if nodes > budget || depth == 0 {
			complete = false
			return s.evaluate(g)
		}
		maximizing := g.Turn%2 == s.team
		v := math.Inf(1)
		if maximizing {
			v = math.Inf(-1)
		}
		for _, c := range s.children(g, false) {
			child := visit(&c.state, depth-1, alpha, beta)
			if maximizing {
				v = math.Max(v, child)
				alpha = math.Max(alpha, v)
			} else {
				v = math.Min(v, child)
				beta = math.Min(beta, v)
			}
			if beta <= alpha || !complete {
				break
			}
		}
		return v
	}
	best := botOption{}
	value := math.Inf(-1)
	for _, c := range choices {
		v := visit(&c.state, 64, value, math.Inf(1))
		if !complete {
			return botOption{}, false
		}
		if v > value {
			value = v
			best = c.option
		}
	}
	return best, len(choices) > 0
}
