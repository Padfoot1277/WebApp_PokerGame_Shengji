package guandan

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"sort"
)

type Seat struct {
	UID      string `json:"uid"`
	Name     string `json:"name"`
	Ready    bool   `json:"ready"`
	IsBot    bool   `json:"isBot,omitempty"`
	BotOrder int    `json:"botOrder,omitempty"`
}
type Move struct {
	Cards   []Card   `json:"cards"`
	Pattern *Pattern `json:"pattern,omitempty"`
	Pass    bool     `json:"pass"`
}
type Tribute struct {
	From     int   `json:"from"`
	To       int   `json:"to"`
	Card     Card  `json:"card"`
	Returned *Card `json:"returned,omitempty"`
}
type Game struct {
	RecordEnabled bool      `json:"recordEnabled"`
	Played        []Card    `json:"played"`
	Phase         string    `json:"phase"`
	Seats         [4]Seat   `json:"seats"`
	Hands         [4][]Card `json:"hands"`
	Levels        [2]int    `json:"levels"`
	Level         int       `json:"level"`
	PlayingTeam   int       `json:"playingTeam"`
	Round         int       `json:"round"`
	Turn          int       `json:"turn"`
	LastSeat      int       `json:"lastSeat"`
	Last          *Move     `json:"last"`
	Moves         [4]*Move  `json:"moves"`
	Previous      [4]*Move  `json:"previous"`
	Passes        int       `json:"passes"`
	Finish        []int     `json:"finish"`
	LastFinish    []int     `json:"lastFinish"`
	Tributes      []Tribute `json:"tributes"`
	Result        string    `json:"result"`
	Notice        string    `json:"notice"`
	Version       int       `json:"version"`
}

func NewGame() Game {
	return Game{Phase: "lobby", Levels: [2]int{2, 2}, Level: 2, Turn: -1, LastSeat: -1}
}
func (g *Game) SeatOf(uid string) int {
	for i, s := range g.Seats {
		if s.UID == uid {
			return i
		}
	}
	return -1
}
func (g *Game) active() int {
	n := 0
	for _, h := range g.Hands {
		if len(h) > 0 {
			n++
		}
	}
	return n
}
func (g *Game) next(seat int) int {
	for i := 1; i <= 4; i++ {
		s := (seat + i) % 4
		if len(g.Hands[s]) > 0 {
			return s
		}
	}
	return -1
}
func (g *Game) Cards(seat int, ids []int) ([]Card, error) {
	if seat < 0 || seat > 3 || len(ids) == 0 || len(ids) > 10 {
		return nil, errors.New("请选择1至10张手牌")
	}
	seen := map[int]bool{}
	cards := []Card{}
	for _, id := range ids {
		if seen[id] {
			return nil, errors.New("不能重复选择同一张牌")
		}
		seen[id] = true
		found := false
		for _, c := range g.Hands[seat] {
			if c.ID == id {
				cards = append(cards, c)
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("选择的牌不在你的手中")
		}
	}
	return cards, nil
}
func (g *Game) remove(seat int, cards []Card) {
	ids := map[int]bool{}
	for _, c := range cards {
		ids[c.ID] = true
	}
	h := []Card{}
	for _, c := range g.Hands[seat] {
		if !ids[c.ID] {
			h = append(h, c)
		}
	}
	g.Hands[seat] = h
}
func (g *Game) sortHands() {
	for i := range g.Hands {
		sort.Slice(g.Hands[i], func(a, b int) bool {
			ca, cb := g.Hands[i][a], g.Hands[i][b]
			if power(ca.Rank, g.Level) != power(cb.Rank, g.Level) {
				return power(ca.Rank, g.Level) > power(cb.Rank, g.Level)
			}
			if ca.Suit != cb.Suit {
				return ca.Suit < cb.Suit
			}
			return ca.ID < cb.ID
		})
	}
}

func (g *Game) Deal() error {
	g.Level = g.Levels[g.PlayingTeam]
	deck := make([]Card, 0, 108)
	for copy := 0; copy < 2; copy++ {
		for _, suit := range []string{"S", "H", "D", "C"} {
			for r := 2; r <= 14; r++ {
				deck = append(deck, Card{len(deck), suit, r})
			}
		}
		deck = append(deck, Card{len(deck), "SJ", 15})
		deck = append(deck, Card{len(deck), "BJ", 16})
	}
	for i := len(deck) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := int(n.Int64())
		deck[i], deck[j] = deck[j], deck[i]
	}
	for i := 0; i < 4; i++ {
		g.Hands[i] = append([]Card{}, deck[i*27:(i+1)*27]...)
		g.Seats[i].Ready = false
	}
	g.Played = nil
	g.Round++
	g.Phase = "play"
	g.Last = nil
	g.LastSeat = -1
	g.Moves = [4]*Move{}
	g.Previous = [4]*Move{}
	g.Passes = 0
	g.Finish = nil
	g.Tributes = nil
	g.Notice = "新一局开始"
	g.Result = ""
	if len(g.LastFinish) == 0 {
		n, err := rand.Int(rand.Reader, big.NewInt(4))
		if err != nil {
			return err
		}
		g.Turn = int(n.Int64())
	} else {
		g.setupTribute()
	}
	g.sortHands()
	return nil
}

func (g *Game) setupTribute() {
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

func (g *Game) Return(seat int, ids []int) error {
	if g.Phase != "return" || len(ids) != 1 {
		return errors.New("还贡时请选择一张牌")
	}
	index := -1
	for i, t := range g.Tributes {
		if t.To == seat && t.Returned == nil {
			index = i
		}
	}
	if index < 0 {
		return errors.New("当前无需你还贡")
	}
	cards, err := g.Cards(seat, ids)
	if err != nil {
		return err
	}
	c := cards[0]
	// If there is no card <=10, return the smallest natural-rank card.
	min := 17
	for _, h := range g.Hands[seat] {
		if h.Rank < min {
			min = h.Rank
		}
	}
	if c.Rank > 10 && (min <= 10 || c.Rank != min) {
		return errors.New("须还点数不超过10的牌；没有时还最小点数牌")
	}
	g.remove(seat, cards)
	g.Tributes[index].Returned = &c
	for _, t := range g.Tributes {
		if t.Returned == nil {
			return nil
		}
	}
	for _, t := range g.Tributes {
		g.Hands[t.From] = append(g.Hands[t.From], *t.Returned)
	}
	g.sortHands()
	g.Phase = "play"
	g.Notice = "还贡完成，由向头游进贡者领出"
	return nil
}

func (g *Game) Play(seat int, ids []int, key string) error {
	if g.Phase != "play" || seat != g.Turn {
		return errors.New("尚未轮到你出牌")
	}
	cards, err := g.Cards(seat, ids)
	if err != nil {
		return err
	}
	patterns := Patterns(cards, g.Level)
	var chosen *Pattern
	for _, p := range patterns {
		if key != "" && p.Key != key {
			continue
		}
		if g.Last != nil && !Beats(p, *g.Last.Pattern, g.Level) {
			continue
		}
		copy := p
		chosen = &copy
		break
	}
	if chosen == nil {
		return errors.New("牌型不合法，或不能压过当前出牌")
	}
	if g.Last == nil {
		g.Previous = g.Moves
		g.Moves = [4]*Move{}
	}
	m := &Move{Cards: cards, Pattern: chosen}
	g.Moves[seat] = m
	g.Last = m
	g.LastSeat = seat
	g.Passes = 0
	g.remove(seat, cards)
	g.Played = append(g.Played, cards...)
	g.Notice = g.Seats[seat].Name + "：" + chosen.Label
	if len(g.Hands[seat]) == 0 {
		g.Finish = append(g.Finish, seat)
		if len(g.Finish) >= 3 || (len(g.Finish) == 2 && g.Finish[0]%2 == g.Finish[1]%2) {
			for s := g.next(seat); len(g.Finish) < 4; s = (s + 1) % 4 {
				found := false
				for _, f := range g.Finish {
					if f == s {
						found = true
					}
				}
				if !found {
					g.Finish = append(g.Finish, s)
				}
			}
			g.settle()
			return nil
		}
	}
	g.Turn = g.next(seat)
	return nil
}

func (g *Game) Pass(seat int) error {
	if g.Phase != "play" || g.Turn != seat {
		return errors.New("尚未轮到你出牌")
	}
	if g.Last == nil {
		return errors.New("领出者必须出牌，不能过")
	}
	g.Moves[seat] = &Move{Cards: []Card{}, Pass: true}
	g.Passes++
	g.Notice = g.Seats[seat].Name + "：过"
	needed := g.active()
	if len(g.Hands[g.LastSeat]) > 0 {
		needed--
	}
	if g.Passes >= needed {
		leader := g.LastSeat
		if len(g.Hands[leader]) == 0 {
			leader = (leader + 2) % 4
			if len(g.Hands[leader]) == 0 {
				leader = g.next(g.LastSeat)
			}
			g.Notice = "本墩结束，对家借风领出"
		} else {
			g.Notice = "本墩结束，由最后出牌者重新领出"
		}
		g.Turn = leader
		g.Last = nil
		g.Passes = 0
	} else {
		g.Turn = g.next(seat)
	}
	return nil
}

func (g *Game) settle() {
	head := g.Finish[0]
	team := head % 2
	matePlace := 4
	for i, s := range g.Finish {
		if s == (head+2)%4 {
			matePlace = i + 1
		}
	}
	delta := 1
	if matePlace == 2 {
		delta = 3
	}
	if matePlace == 3 {
		delta = 2
	}
	g.Phase = "settle"
	g.Turn = -1
	g.Result = []string{"A组", "B组"}[team] + "获得头游，升" + rankName(delta) + "级"
	if g.Level == 14 && g.PlayingTeam == team && matePlace < 4 {
		g.Phase = "over"
		g.Result = []string{"A组", "B组"}[team] + "成功过A，获得本场胜利"
	} else {
		g.Levels[team] += delta
		if g.Levels[team] > 14 {
			g.Levels[team] = 14
		}
	}
	g.PlayingTeam = team
	g.LastFinish = append([]int{}, g.Finish...)
	for i := range g.Seats {
		g.Seats[i].Ready = false
	}
	g.Notice = g.Result
}

func decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, v) != nil {
		return errors.New("请求格式有误")
	}
	return nil
}
