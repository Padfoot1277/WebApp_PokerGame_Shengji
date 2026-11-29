package guandan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"upgrade-lan/internal/transport"
)

type receipt struct {
	ID      string `json:"id"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}
type savedRoom struct {
	Game     Game                 `json:"game"`
	Receipts map[string][]receipt `json:"receipts"`
	Updated  time.Time            `json:"updated"`
	Action   *roomAction          `json:"action,omitempty"`
}
type room struct {
	botScheduled bool
	savedRoom
	clients map[string]transport.Client
}
type Manager struct {
	mu    sync.Mutex
	rooms map[string]*room
	dir   string
}

func NewManager() *Manager {
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	return &Manager{rooms: map[string]*room{}, dir: filepath.Join(dir, "guandan")}
}
func (m *Manager) path(id string) string {
	sum := sha256.Sum256([]byte(id))
	return filepath.Join(m.dir, hex.EncodeToString(sum[:])+".json")
}
func (m *Manager) save(id string, r *room) error {
	if err := os.MkdirAll(m.dir, 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(r.savedRoom)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(m.dir, "room-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, m.path(id))
}
func (m *Manager) CleanupExpired(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.rooms {
		if r.Action != nil && now.Sub(r.Action.Created) >= 5*time.Minute {
			r.expireAction(now)
			m.broadcast(id, r)
		}
		if now.Sub(r.Updated) > 24*time.Hour {
			for _, c := range r.clients {
				_ = c.Close()
			}
			delete(m.rooms, id)
			_ = os.Remove(m.path(id))
		} else if len(r.clients) == 0 && now.Sub(r.Updated) > 30*time.Minute {
			delete(m.rooms, id)
		}
	}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, err := e.Info()
		if err == nil && now.Sub(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(m.dir, e.Name()))
		}
	}
}
func (m *Manager) OnConnect(c transport.Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[c.RoomID()]
	if r == nil {
		if len(m.rooms) >= 256 {
			_ = c.Close()
			return
		}
		r = &room{savedRoom: savedRoom{Game: NewGame(), Receipts: map[string][]receipt{}, Updated: time.Now()}, clients: map[string]transport.Client{}}
		if raw, err := os.ReadFile(m.path(c.RoomID())); err == nil {
			var saved savedRoom
			if json.Unmarshal(raw, &saved) != nil {
				_ = c.SendJSON(map[string]any{"type": "error", "message": "房间存档无法读取，请联系管理员"})
				_ = c.Close()
				return
			}
			if time.Since(saved.Updated) < 24*time.Hour {
				r.savedRoom = saved
				r.Action = nil
				for i := range r.Game.Seats {
					r.Game.Seats[i].Ready = false
				}
			}
		} else if !os.IsNotExist(err) {
			_ = c.Close()
			return
		}
		if r.Receipts == nil {
			r.Receipts = map[string][]receipt{}
		}
		m.rooms[c.RoomID()] = r
	}
	if len(r.clients) >= 64 {
		_ = c.Close()
		return
	}
	r.clients[c.UID()] = c
	r.Updated = time.Now()
	token, name := "", "牌友"
	if identity, ok := c.(interface {
		Token() string
		Name() string
	}); ok {
		token = identity.Token()
		name = identity.Name()
	}
	if s := r.Game.SeatOf(c.UID()); s >= 0 {
		r.cancelAction("原牌手已重新连接，待确认申请已取消")
		r.Game.Seats[s].Name = name
	}
	_ = c.SendJSON(map[string]any{"type": "hello", "uid": c.UID(), "token": token, "name": name})
	m.broadcast(c.RoomID(), r)
}
func (m *Manager) OnDisconnect(c transport.Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[c.RoomID()]
	if r == nil || r.clients[c.UID()] != c {
		return
	}
	delete(r.clients, c.UID())
	if r.Action != nil && (r.Game.SeatOf(c.UID()) >= 0 || r.Action.Applicant == c.UID()) {
		r.cancelAction("申请者或原牌手已离线，待确认申请已取消")
	}
	if seat := r.Game.SeatOf(c.UID()); seat >= 0 {
		r.Game.Seats[seat].Ready = false
	}
	m.broadcast(c.RoomID(), r)
}

func snapshot(id string, r *room, uid string) map[string]any {
	g := &r.Game
	mine := g.SeatOf(uid)
	seats := make([]map[string]any, 4)
	for i, s := range g.Seats {
		place := 0
		for j, f := range g.Finish {
			if f == i {
				place = j + 1
			}
		}
		seats[i] = map[string]any{"name": s.Name, "occupied": s.UID != "", "ready": s.Ready, "online": s.IsBot || r.clients[s.UID] != nil, "isBot": s.IsBot, "count": len(g.Hands[i]), "place": place}
	}
	hand := []Card{}
	if mine >= 0 {
		hand = append(hand, g.Hands[mine]...)
	}
	tributes := append([]Tribute{}, g.Tributes...)
	returned := make([]bool, len(tributes))
	for i := range tributes {
		returned[i] = tributes[i].Returned != nil
		if g.Phase == "tribute" {
			tributes[i].Card = Card{}
		} else {
			tributes[i].Submitted = true // Compatible with saves from before manual tribute.
		}
		if g.Phase == "return" || g.Phase == "tribute" {
			tributes[i].Returned = nil
		}
	}
	var action any
	if a := r.Action; a != nil {
		eligible := [4]bool{}
		for i, uid := range a.Eligible {
			eligible[i] = uid != ""
		}
		action = map[string]any{"id": a.ID, "kind": a.Kind, "seat": a.Seat, "name": a.Name, "eligible": eligible, "votes": a.Votes, "mine": a.Applicant == uid, "expires": a.Created.Add(5 * time.Minute).UnixMilli()}
	}
	return map[string]any{"roomId": id, "mySeat": mine, "phase": g.Phase, "seats": seats, "hand": hand, "levels": g.Levels, "level": g.Level, "playingTeam": g.PlayingTeam, "round": g.Round, "turn": g.Turn, "lastSeat": g.LastSeat, "last": g.Last, "moves": g.Moves, "previous": g.Previous, "finish": g.Finish, "tributes": tributes, "returned": returned, "result": g.Result, "notice": g.Notice, "version": g.Version, "action": action, "exchangeLog": append([]string{}, g.ExchangeLog...), "exchangeReason": g.ExchangeReason, "recordEnabled": g.RecordEnabled, "record": recordCounts(g)}
}
func (m *Manager) broadcast(id string, r *room) {
	m.scheduleBot(id, r)
	for uid, c := range r.clients {
		_ = c.SendJSON(map[string]any{"type": "snapshot", "state": snapshot(id, r, uid)})
	}
}
func ack(c transport.Client, rec receipt, version int) {
	_ = c.SendJSON(map[string]any{"type": "ack", "reqId": rec.ID, "ok": rec.OK, "message": rec.Message, "version": version})
}

func (m *Manager) OnMessage(c transport.Client, typ string, payload json.RawMessage, reqID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[c.RoomID()]
	if r == nil || r.clients[c.UID()] != c {
		return
	}
	r.expireAction(time.Now())
	for _, rec := range r.Receipts[c.UID()] {
		if rec.ID == reqID {
			ack(c, rec, r.Game.Version)
			_ = c.SendJSON(map[string]any{"type": "snapshot", "state": snapshot(c.RoomID(), r, c.UID())})
			return
		}
	}
	if typ == "game.analyze" {
		var p struct {
			IDs []int `json:"cardIds"`
		}
		err := decode(payload, &p)
		var patterns []Pattern
		if err == nil {
			var cards []Card
			cards, err = r.Game.Cards(r.Game.SeatOf(c.UID()), p.IDs)
			if err == nil {
				patterns = Patterns(cards, r.Game.Level)
			}
		}
		if err != nil {
			ack(c, receipt{reqID, false, err.Error()}, r.Game.Version)
		} else {
			_ = c.SendJSON(map[string]any{"type": "analysis", "cardIds": p.IDs, "patterns": patterns})
			ack(c, receipt{reqID, true, ""}, r.Game.Version)
		}
		return
	}
	// Persist state and its receipt together; roll back both on storage errors.
	before, _ := json.Marshal(r.savedRoom)
	err := m.apply(r, c, typ, payload)
	if err != nil {
		var restored savedRoom
		_ = json.Unmarshal(before, &restored)
		r.savedRoom = restored
	}
	message := ""
	if err != nil {
		message = err.Error()
	} else {
		r.Game.Version++
	}
	rec := receipt{reqID, err == nil, message}
	list := append(r.Receipts[c.UID()], rec)
	if len(list) > 128 {
		list = list[len(list)-128:]
	}
	// Bound observer receipt memory as well as per-player history.
	if len(r.Receipts) < 512 || r.Receipts[c.UID()] != nil {
		r.Receipts[c.UID()] = list
	}
	r.Updated = time.Now()
	if saveErr := m.save(c.RoomID(), r); saveErr != nil {
		var restored savedRoom
		_ = json.Unmarshal(before, &restored)
		r.savedRoom = restored
		log.Printf("guandan room save failed: %v", saveErr)
		ack(c, receipt{reqID, false, "保存失败，本次操作未生效，请重试"}, r.Game.Version)
		return
	}
	ack(c, rec, r.Game.Version)
	m.broadcast(c.RoomID(), r)
}

func (m *Manager) apply(r *room, c transport.Client, typ string, raw json.RawMessage) error {
	g := &r.Game
	seat := g.SeatOf(c.UID())
	between := g.Phase == "lobby" || g.Phase == "settle" || g.Phase == "over"
	switch typ {
	case "room.set_record":
		if g.Phase != "lobby" {
			return errors.New("只能在准备阶段设置")
		}
		var p struct {
			Enabled *bool `json:"recordEnabled"`
		}
		if decode(raw, &p) != nil || p.Enabled == nil {
			return errors.New("设置格式错误")
		}
		g.RecordEnabled = *p.Enabled
		for i := range g.Seats {
			g.Seats[i].Ready = g.Seats[i].IsBot
		}
		return nil
	case "room.add_bot", "room.remove_bot":
		if g.Phase != "lobby" {
			return errors.New("只能在准备阶段增减机器人")
		}
		if typ == "room.add_bot" {
			order := 0
			empty := -1
			for i, s := range g.Seats {
				if s.UID == "" && empty < 0 {
					empty = i
				}
				if s.BotOrder > order {
					order = s.BotOrder
				}
			}
			if empty < 0 {
				return errors.New("没有空座位")
			}
			g.Seats[empty] = Seat{UID: fmt.Sprintf("guandan-bot:%d:%d", empty, order+1), Name: fmt.Sprintf("机器人%d", order+1), IsBot: true, BotOrder: order + 1, Ready: true}
		} else {
			target := -1
			for i, s := range g.Seats {
				if s.IsBot && (target < 0 || s.BotOrder > g.Seats[target].BotOrder) {
					target = i
				}
			}
			if target < 0 {
				return errors.New("没有机器人")
			}
			g.Seats[target] = Seat{}
		}
		r.cancelAction("座位已变化，待确认申请已取消")
		return nil
	case "room.reset_lobby":
		if g.Phase != "lobby" {
			return errors.New("只能在准备阶段切换玩法")
		}
		g.Seats = [4]Seat{}
		g.Hands = [4][]Card{}
		g.RecordEnabled = false
		g.Played = nil
		return nil
	case "room.request_replace", "room.request_reset", "room.approve", "room.cancel":
		return m.roomAction(r, c, typ, raw)
	case "room.sit":
		if !between {
			return errors.New("请等本局结束后再入座，或申请接替离线玩家")
		}
		var p struct {
			Seat *int `json:"seat"`
		}
		if err := decode(raw, &p); err != nil {
			return err
		}
		if p.Seat == nil || *p.Seat < 0 || *p.Seat > 3 {
			return errors.New("请选择有效座位")
		}
		if g.Seats[*p.Seat].UID != "" && g.Seats[*p.Seat].UID != c.UID() {
			return errors.New("座位已有人")
		}
		if seat >= 0 {
			g.Seats[seat] = Seat{}
			g.Hands[seat] = nil
		}
		name := "牌友"
		if n, ok := c.(interface{ Name() string }); ok {
			name = n.Name()
		}
		g.Seats[*p.Seat] = Seat{UID: c.UID(), Name: name}
		r.cancelAction("座位已变化，待确认申请已取消")
		return nil
	case "room.leave":
		if !between {
			return errors.New("本场进行中，座位将保留供重连")
		}
		if seat >= 0 {
			g.Seats[seat] = Seat{}
			g.Hands[seat] = nil
			r.cancelAction("座位已变化，待确认申请已取消")
		}
		return nil
	}
	if seat < 0 {
		return errors.New("请先入座，观战者不能操作")
	}
	switch typ {
	case "game.ready":
		if !between {
			return errors.New("当前正在对局")
		}
		g.Seats[seat].Ready = !g.Seats[seat].Ready
		return nil
	case "game.start":
		if !between {
			return errors.New("当前不能开局")
		}
		for _, s := range g.Seats {
			if s.UID == "" || !s.Ready || (!s.IsBot && r.clients[s.UID] == nil) {
				return errors.New("需要四人在线并全部准备")
			}
		}
		if g.Phase == "over" {
			seats := g.Seats
			version := g.Version
			record := g.RecordEnabled
			*g = NewGame()
			g.RecordEnabled = record
			g.Seats = seats
			g.Version = version
		}
		return g.Deal()
	case "game.play", "game.return", "game.tribute":
		var p struct {
			IDs     []int  `json:"cardIds"`
			Pattern string `json:"pattern"`
		}
		if err := decode(raw, &p); err != nil {
			return err
		}
		if typ == "game.tribute" {
			return g.GiveTribute(seat, p.IDs)
		}
		if typ == "game.return" {
			return g.Return(seat, p.IDs)
		}
		return g.Play(seat, p.IDs, p.Pattern)
	case "game.pass":
		return g.Pass(seat)
	default:
		return errors.New("不支持的掼蛋操作")
	}
}
