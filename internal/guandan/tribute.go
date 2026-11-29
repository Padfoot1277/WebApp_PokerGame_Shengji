package guandan

import (
	"errors"
	"fmt"
	"strings"
)

func cardText(c Card) string {
	if c.Rank >= 15 {
		return rankName(c.Rank)
	}
	return map[string]string{"S": "♠", "H": "♥", "C": "♣", "D": "♦"}[c.Suit] + rankName(c.Rank)
}
func (g *Game) seatName(seat int) string {
	if seat >= 0 && seat < 4 && g.Seats[seat].Name != "" {
		return g.Seats[seat].Name
	}
	return fmt.Sprintf("座位%d", seat+1)
}
func (g *Game) exchangeNotice(message string) {
	g.Notice = message
	g.ExchangeLog = append(g.ExchangeLog, message)
	if len(g.ExchangeLog) > 32 {
		g.ExchangeLog = g.ExchangeLog[len(g.ExchangeLog)-32:]
	}
}
func (g *Game) largestTribute(seat int) Card {
	best := Card{Rank: -1}
	for _, c := range g.Hands[seat] {
		if !wild(c, g.Level) && (best.Rank < 0 || power(c.Rank, g.Level) > power(best.Rank, g.Level)) {
			best = c
		}
	}
	return best
}
func (g *Game) setupTribute() {
	f := g.LastFinish
	head := f[0]
	losers := []int{f[3]}
	mode := "单贡"
	if head%2 == f[1]%2 {
		losers = []int{f[2], f[3]}
		mode = "双贡（上局双下）"
	}
	ranking := []string{}
	for i, seat := range f {
		ranking = append(ranking, g.seatName(seat)+[]string{"头游", "二游", "三游", "末游"}[i])
	}
	names := []string{}
	kings := 0
	for _, seat := range losers {
		names = append(names, g.seatName(seat))
		for _, c := range g.Hands[seat] {
			if c.Rank == 16 {
				kings++
			}
		}
	}
	g.ExchangeReason = "上局：" + strings.Join(ranking, "、") + "。本局" + mode + "：" + strings.Join(names, "、") + "需要进贡。"
	if kings == 2 {
		g.Turn = head
		g.ExchangeReason += "进贡方合计持有两张大王，抗贡，无需进贡和还贡，由" + g.seatName(head) + "领出。"
		g.exchangeNotice(g.ExchangeReason)
		return
	}
	g.Tributes = nil
	for _, seat := range losers {
		to := -1
		if len(losers) == 1 {
			to = head
		}
		g.Tributes = append(g.Tributes, Tribute{From: seat, To: to})
	}
	g.Phase = "tribute"
	g.Turn = -1
	g.exchangeNotice(g.ExchangeReason + "请各自在手牌中选择一张最大的非逢人配牌，点击确认进贡。")
}

func (g *Game) GiveTribute(seat int, ids []int) error {
	if g.Phase != "tribute" || len(ids) != 1 {
		return errors.New("进贡时请选择一张最大的非逢人配牌")
	}
	index := -1
	for i, t := range g.Tributes {
		if t.From == seat && !t.Submitted {
			index = i
			break
		}
	}
	if index < 0 {
		return errors.New("当前无需你进贡，或你已经确认进贡")
	}
	cards, err := g.Cards(seat, ids)
	if err != nil {
		return err
	}
	c := cards[0]
	if wild(c, g.Level) {
		return errors.New("逢人配不能进贡，请选择最大的非逢人配牌")
	}
	largest := g.largestTribute(seat)
	if power(c.Rank, g.Level) != power(largest.Rank, g.Level) {
		return fmt.Errorf("进贡必须选择最大的非逢人配牌，当前最大为%s", cardText(largest))
	}
	g.Tributes[index].Card = c
	g.Tributes[index].Submitted = true
	pending := []string{}
	for _, t := range g.Tributes {
		if !t.Submitted {
			pending = append(pending, g.seatName(t.From))
		}
	}
	if len(pending) > 0 {
		g.exchangeNotice(g.seatName(seat) + "已确认进贡，等待" + strings.Join(pending, "、") + "确认；全部确认后一起交付贡牌。")
		return nil
	}
	head := g.LastFinish[0]
	if len(g.Tributes) == 2 {
		if power(g.Tributes[0].Card.Rank, g.Level) < power(g.Tributes[1].Card.Rank, g.Level) {
			g.Tributes[0], g.Tributes[1] = g.Tributes[1], g.Tributes[0]
		}
		g.Tributes[0].To = head
		g.Tributes[1].To = (head + 2) % 4
		if g.Tributes[0].Card.Rank == g.Tributes[1].Card.Rank {
			for i := range g.Tributes {
				g.Tributes[i].To = (g.Tributes[i].From + 3) % 4
			}
		}
	}
	details := []string{}
	for _, t := range g.Tributes {
		g.remove(t.From, []Card{t.Card})
		g.Hands[t.To] = append(g.Hands[t.To], t.Card)
		if t.To == head {
			g.Turn = t.From
		}
		details = append(details, fmt.Sprintf("%s向%s进贡%s", g.seatName(t.From), g.seatName(t.To), cardText(t.Card)))
	}
	g.sortHands()
	g.Phase = "return"
	g.exchangeNotice(strings.Join(details, "；") + "。进贡完成，请收贡者各选一张不超过10的牌还贡；没有时还最小自然点数牌。")
	return nil
}
