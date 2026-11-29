package guandan

// Frozen automatic tribute implementation for functional equivalence checks.
func (g *Game) legacySetupTribute() {
	f := g.LastFinish
	head := f[0]
	losers := []int{f[3]}
	if f[0]%2 == f[1]%2 {
		losers = []int{f[2], f[3]}
	}
	kings := 0
	for _, s := range losers {
		for _, c := range g.Hands[s] {
			if c.Rank == 16 {
				kings++
			}
		}
	}
	if kings == 2 {
		g.Turn = head
		g.Notice = "进贡方持有两个大王，抗贡；由上局头游领出"
		return
	}
	tribute := func(s int) Card {
		var best Card
		best.Rank = -1
		for _, c := range g.Hands[s] {
			if !wild(c, g.Level) && (best.Rank < 0 || power(c.Rank, g.Level) > power(best.Rank, g.Level)) {
				best = c
			}
		}
		return best
	}
	if len(losers) == 1 {
		g.Tributes = []Tribute{{From: losers[0], To: head, Card: tribute(losers[0])}}
	} else {
		a, b := losers[0], losers[1]
		ca, cb := tribute(a), tribute(b)
		if power(ca.Rank, g.Level) < power(cb.Rank, g.Level) {
			a, b = b, a
			ca, cb = cb, ca
		}
		toA, toB := head, (head+2)%4
		if ca.Rank == cb.Rank {
			toA = (a + 3) % 4
			toB = (b + 3) % 4
		}
		g.Tributes = []Tribute{{From: a, To: toA, Card: ca}, {From: b, To: toB, Card: cb}}
	}
	for _, t := range g.Tributes {
		g.remove(t.From, []Card{t.Card})
		g.Hands[t.To] = append(g.Hands[t.To], t.Card)
		if t.To == head {
			g.Turn = t.From
		}
	}
	g.Phase = "return"
	g.Notice = "进贡已完成，请收贡者各选一张不超过10的牌还贡"
}
