package guandan

import (
	"math"
	"math/bits"
	"sort"
)

type botConfig struct{ Depth, Beam, RootBeam, Nodes, Rollouts, EndCards, EndNodes int }

var roomBotConfig = botConfig{Depth: 4, Beam: 4, RootBeam: 8, Nodes: 600, Rollouts: 2, EndCards: 12, EndNodes: 3000}

// All information stays inside the server. Search uses real Play/Pass transitions,
// including finish order, borrowed lead and level settlement.
func botMove(g *Game, seat int) ([]int, string) { return strategicMove(g, seat, roomBotConfig) }

type optionMask struct {
	option botOption
	mask   uint32
}
type botSearch struct {
	team      int
	config    botConfig
	index     [4]map[int]uint
	options   [4]map[uint32][]botOption
	groups    [4][]optionMask
	costs     [4]map[uint32]float64
	wildcards [4]uint32
	costNodes [4]int
	nodes     int
}

func newBotSearch(g *Game, seat int, config botConfig) *botSearch {
	s := &botSearch{team: seat % 2, config: config}
	for i, h := range g.Hands {
		s.index[i] = map[int]uint{}
		s.options[i] = map[uint32][]botOption{}
		s.costs[i] = map[uint32]float64{0: 0}
		for j, c := range h {
			s.index[i][c.ID] = uint(j)
			if wild(c, g.Level) {
				s.wildcards[i] |= 1 << j
			}
		}
		// Templates choose the first matching physical copies. The reverse
		// assignment lets disjoint groups share a rank (or each use one
		// heart level card) in the hand partition estimate.
		type face struct {
			rank int
			suit string
		}
		buckets := map[face][]uint{}
		for j, c := range h {
			suit := ""
			if wild(c, g.Level) {
				suit = "wild"
			}
			buckets[face{c.Rank, suit}] = append(buckets[face{c.Rank, suit}], uint(j))
			buckets[face{c.Rank, c.Suit}] = append(buckets[face{c.Rank, c.Suit}], uint(j))
		}
		var mirror, suited [32]uint
		for key, positions := range buckets {
			sort.Slice(positions, func(a, b int) bool { return h[positions[a]].ID < h[positions[b]].ID })
			for j, pos := range positions {
				other := positions[len(positions)-1-j]
				if key.suit == "" || key.suit == "wild" {
					mirror[pos] = other
				} else {
					suited[pos] = other
				}
			}
		}
		for _, o := range s.moves(g, i) {
			var mask uint32
			for _, id := range o.IDs {
				mask |= 1 << s.index[i][id]
			}
			s.groups[i] = append(s.groups[i], optionMask{o, mask})
			if len(o.IDs) > 1 {
				var reverse uint32
				for _, id := range o.IDs {
					pos := s.index[i][id]
					m := mirror[pos]
					if o.Pattern.Kind == "flush" {
						m = suited[pos]
					}
					reverse |= 1 << m
				}
				if reverse != mask {
					s.groups[i] = append(s.groups[i], optionMask{o, reverse})
				}
			}
		}
		sort.SliceStable(s.groups[i], func(a, b int) bool { return len(s.groups[i][a].option.IDs) > len(s.groups[i][b].option.IDs) })
	}
	return s
}
func (s *botSearch) mask(g *Game, seat int) uint32 {
	var mask uint32
	for _, c := range g.Hands[seat] {
		mask |= 1 << s.index[seat][c.ID]
	}
	return mask
}
func (s *botSearch) moves(g *Game, seat int) []botOption {
	mask := s.mask(g, seat)
	if v, ok := s.options[seat][mask]; ok {
		return v
	}
	// Enumeration deliberately ignores the target; a cached hand is reusable
	// against different leads and wildcard declarations.
	v := candidateOptions(g, seat)
	s.options[seat][mask] = v
	return v
}
func groupCost(o botOption, level int) float64 {
	if tier(o.Pattern) > 0 {
		return .7
	}
	if len(o.IDs) == 1 && power(o.Pattern.Rank, level) < 11 {
		return 1.2
	}
	return 1 - float64(max(0, power(o.Pattern.Rank, level)-11))*.025
}

// Bounded set partition estimate, not an exact minimum-hand guarantee. Every
// remainder can always be covered by singles. Search groups retain physical
// card IDs so a wildcard or a card in a straight cannot be spent twice.
func (s *botSearch) handCost(g *Game, seat int, mask uint32) float64 {
	if v, ok := s.costs[seat][mask]; ok {
		return v
	}
	if s.costNodes[seat] >= 1200 {
		rest := mask
		cost := 0.
		for _, a := range s.groups[seat] {
			if a.mask&rest == a.mask {
				rest ^= a.mask
				cost += groupCost(a.option, g.Level)
			}
		}
		return cost + float64(bits.OnesCount32(rest))*1.2
	}
	s.costNodes[seat]++
	anchor := uint32(1) << bits.TrailingZeros32(mask)
	best := float64(bits.OnesCount32(mask)) * 1.2
	for _, a := range s.groups[seat] {
		if a.mask&anchor == 0 || a.mask&mask != a.mask {
			continue
		}
		cost := groupCost(a.option, g.Level) + s.handCost(g, seat, mask^a.mask)
		if cost < best {
			best = cost
		}
	}
	s.costs[seat][mask] = best
	return best
}
func (s *botSearch) canBeat(g *Game, seat int, p Pattern) bool {
	for _, o := range s.moves(g, seat) {
		if Beats(o.Pattern, p, g.Level) {
			return true
		}
	}
	return false
}
func finishDelta(g *Game) int {
	if len(g.Finish) < 4 {
		return 0
	}
	head := g.Finish[0]
	place := 4
	for i, v := range g.Finish {
		if v == (head+2)%4 {
			place = i + 1
		}
	}
	if place == 2 {
		return 3
	}
	if place == 3 {
		return 2
	}
	return 1
}
func (s *botSearch) evaluate(g *Game) float64 {
	if g.Phase == "settle" || g.Phase == "over" {
		v := 30000 + float64(finishDelta(g))*5000
		if g.Phase == "over" {
			v += 20000
		}
		if g.Finish[0]%2 != s.team {
			v = -v
		}
		return v
	}
	costs := [2][]float64{}
	cards := [2]int{}
	for i := 0; i < 4; i++ {
		if len(g.Hands[i]) > 0 {
			costs[i%2] = append(costs[i%2], s.handCost(g, i, s.mask(g, i)))
			cards[i%2] += len(g.Hands[i])
		}
	}
	for team := 0; team < 2; team++ {
		for len(costs[team]) < 2 {
			costs[team] = append(costs[team], 0)
		}
	}
	own, enemy := s.team, 1-s.team
	value := float64(cards[enemy]-cards[own]) * 3
	if len(g.Finish) > 0 {
		if g.Finish[0]%2 == own {
			value += 12000
		} else {
			value -= 12000
		}
		for _, v := range costs[enemy] {
			value += v * 180
		}
		for _, v := range costs[own] {
			value -= v * 180
		}
	} else {
		for team := 0; team < 2; team++ {
			sort.Float64s(costs[team])
		}
		value += (costs[enemy][0]-costs[own][0])*180 + (costs[enemy][1]-costs[own][1])*45
	}
	if g.Last != nil {
		sign := 1.
		if g.LastSeat%2 != own {
			sign = -1
		}
		value += sign * 25
		secure := true
		for i := 0; i < 4; i++ {
			if i%2 != g.LastSeat%2 && s.canBeat(g, i, *g.Last.Pattern) {
				secure = false
			}
		}
		if secure {
			value += sign * 100
		}
	} else if g.Turn >= 0 {
		if g.Turn%2 == own {
			value += 45
		} else {
			value -= 45
		}
	}
	return value
}
func simulateBot(g *Game, o botOption) Game {
	n := *g
	n.Finish = append([]int(nil), g.Finish...)
	n.Played = nil
	if len(o.IDs) == 0 {
		_ = n.Pass(n.Turn)
	} else {
		_ = n.Play(n.Turn, o.IDs, o.Pattern.Key)
	}
	return n
}

type rankedBotMove struct {
	option botOption
	state  Game
	score  float64
}

func (s *botSearch) children(g *Game, root bool) []rankedBotMove {
	seat := g.Turn
	options := []botOption{}
	for _, o := range s.moves(g, seat) {
		if g.Last == nil || Beats(o.Pattern, *g.Last.Pattern, g.Level) {
			options = append(options, o)
		}
	}
	if g.Last != nil {
		options = append(options, botOption{})
	}
	result := make([]rankedBotMove, 0, len(options))
	sign := 1.
	if seat%2 != s.team {
		sign = -1
	}
	for _, o := range options {
		n := simulateBot(g, o)
		v := s.evaluate(&n)
		// Stable ordering preserves scarce controls when two lines evaluate alike.
		penalty := 0.
		if len(o.IDs) > 0 {
			penalty = float64(power(o.Pattern.Rank, g.Level)) * .3
			penalty += 12 * float64(bits.OnesCount32(s.wildcards[seat]&^s.mask(&n, seat)))
			if tier(o.Pattern) > 0 {
				penalty += 18
			}
		}
		result = append(result, rankedBotMove{o, n, v - sign*penalty})
	}
	sort.SliceStable(result, func(i, j int) bool { return sign*result[i].score > sign*result[j].score })
	width := s.config.Beam
	if root {
		width = s.config.RootBeam
	}
	// Keep passing available even when a heuristic dislikes it: letting a
	// partner keep control is an intentional action, not a fallback.
	if len(result) > width {
		kept := append([]rankedBotMove(nil), result[:width]...)
		for _, r := range result[width:] {
			if len(r.option.IDs) == 0 {
				kept = append(kept, r)
				break
			}
		}
		return kept
	}
	return result
}
func (s *botSearch) search(g *Game, depth int, alpha, beta float64) float64 {
	s.nodes++
	if depth == 0 || s.nodes >= s.config.Nodes || g.Phase != "play" {
		return s.evaluate(g)
	}
	maximizing := g.Turn%2 == s.team
	best := math.Inf(1)
	if maximizing {
		best = math.Inf(-1)
	}
	for _, child := range s.children(g, false) {
		v := s.search(&child.state, depth-1, alpha, beta)
		if maximizing {
			best = math.Max(best, v)
			alpha = math.Max(alpha, best)
		} else {
			best = math.Min(best, v)
			beta = math.Min(beta, best)
		}
		if beta <= alpha {
			break
		}
	}
	return best
}

// Look at both halves of a two-play exit. Generating the finishing
// combination first can reveal a legal opening with physical cards that
// the canonical templates would have taken from that finishing hand.
func (s *botSearch) twoPlayExit(g *Game, seat int) (botOption, bool) {
	hand := g.Hands[seat]
	if len(hand) < 2 || len(hand) > 20 || (g.Last != nil && g.LastSeat%2 == seat%2) {
		return botOption{}, false
	}
	checked := map[uint32]bool{}
	for _, finish := range s.moves(g, seat) {
		if len(hand)-len(finish.IDs) > 10 || len(hand) == len(finish.IDs) {
			continue
		}
		var mask uint32
		for _, id := range finish.IDs {
			mask |= 1 << s.index[seat][id]
		}
		if checked[mask] {
			continue
		}
		checked[mask] = true
		lead := make([]Card, 0, len(hand)-len(finish.IDs))
		for j, c := range hand {
			if mask&(1<<j) == 0 {
				lead = append(lead, c)
			}
		}
		for _, p := range Patterns(lead, g.Level) {
			if g.Last != nil && !Beats(p, *g.Last.Pattern, g.Level) {
				continue
			}
			if s.canBeat(g, (seat+1)%4, p) || s.canBeat(g, (seat+3)%4, p) {
				continue
			}
			ids := make([]int, len(lead))
			for i, c := range lead {
				ids[i] = c.ID
			}
			return botOption{ids, p}, true
		}
	}
	return botOption{}, false
}

func strategicMove(g *Game, seat int, config botConfig) ([]int, string) {
	// Always take an immediately legal finish, including a wildcard declaration.
	for _, p := range Patterns(g.Hands[seat], g.Level) {
		if g.Last == nil || Beats(p, *g.Last.Pattern, g.Level) {
			ids := make([]int, len(g.Hands[seat]))
			for i, c := range g.Hands[seat] {
				ids[i] = c.ID
			}
			sort.Ints(ids)
			return ids, p.Key
		}
	}
	s := newBotSearch(g, seat, config)
	total := 0
	for _, h := range g.Hands {
		total += len(h)
	}
	if total <= config.EndCards && config.EndNodes > 0 {
		if option, solved := s.solveEndgame(g, config.EndNodes); solved {
			return option.IDs, option.Pattern.Key
		}
	}
	if option, ok := s.twoPlayExit(g, seat); ok {
		return option.IDs, option.Pattern.Key
	}
	choices := s.children(g, true)
	if len(choices) == 0 {
		return nil, ""
	}
	best := choices[0].option
	value := math.Inf(-1)
	if config.Rollouts > 0 {
		for _, c := range choices {
			v := 0.
			for model := 0; model < config.Rollouts; model++ {
				v += s.rollout(c.state, model)
			}
			v /= float64(config.Rollouts)
			v += c.score * .0001
			if v > value {
				value = v
				best = c.option
			}
		}
		return best.IDs, best.Pattern.Key
	}
	s.config.Nodes = max(1, config.Nodes/len(choices))
	for _, c := range choices {
		s.nodes = 0
		v := s.search(&c.state, config.Depth-1, math.Inf(-1), math.Inf(1))
		if v > value {
			value = v
			best = c.option
		}
	}
	return best.IDs, best.Pattern.Key
}
