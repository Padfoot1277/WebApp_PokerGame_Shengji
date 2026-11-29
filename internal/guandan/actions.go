package guandan

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"upgrade-lan/internal/transport"
)

// Capture the electorate. A connection or seat change cancels the proposal
// instead of silently reducing the number of approvals it needs.
type roomAction struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Seat      int       `json:"seat"`
	Applicant string    `json:"applicant"`
	Name      string    `json:"name"`
	Eligible  [4]string `json:"eligible"`
	Votes     [4]bool   `json:"votes"`
	Created   time.Time `json:"created"`
}

func (r *room) cancelAction(message string) {
	if r.Action != nil {
		r.Action = nil
		r.Game.Notice = message
	}
}
func (r *room) expireAction(now time.Time) {
	if r.Action != nil && now.Sub(r.Action.Created) >= 5*time.Minute {
		r.cancelAction("房间申请已超时取消")
	}
}
func (m *Manager) roomAction(r *room, c transport.Client, typ string, raw json.RawMessage) error {
	g := &r.Game
	seat := g.SeatOf(c.UID())
	switch typ {
	case "room.request_replace", "room.request_reset":
		if r.Action != nil {
			return errors.New("已有待确认申请，请先同意或取消")
		}
		a := &roomAction{Seat: -1, Applicant: c.UID(), Created: time.Now()}
		var nonce [12]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		a.ID = hex.EncodeToString(nonce[:])
		if n, ok := c.(interface{ Name() string }); ok {
			a.Name = n.Name()
		}
		if typ == "room.request_replace" {
			if seat >= 0 {
				return errors.New("已入座玩家不能申请替补")
			}
			var p struct {
				Seat *int `json:"seat"`
			}
			if err := decode(raw, &p); err != nil {
				return err
			}
			if p.Seat == nil || *p.Seat < 0 || *p.Seat > 3 {
				return errors.New("请选择离线座位")
			}
			target := g.Seats[*p.Seat]
			if target.UID == "" || target.IsBot || r.clients[target.UID] != nil {
				return errors.New("只能申请接替离线玩家")
			}
			a.Kind = "replace"
			a.Seat = *p.Seat
		} else {
			if seat < 0 {
				return errors.New("只有已入座玩家可以申请结束本场")
			}
			if g.Phase == "lobby" {
				return errors.New("当前尚未开赛，可直接离开座位")
			}
			a.Kind = "reset"
			a.Votes[seat] = true
		}
		count := 0
		for i, s := range g.Seats {
			if s.UID != "" && r.clients[s.UID] != nil {
				a.Eligible[i] = s.UID
				count++
			}
		}
		if count == 0 {
			return errors.New("需要至少一名原牌手在线确认；原玩家可使用本机身份恢复座位")
		}
		r.Action = a
		if a.Kind == "replace" {
			g.Notice = a.Name + "申请接替离线座位，请在线牌手确认"
		} else {
			g.Notice = a.Name + "申请结束本场，确认后清除本场进度并返回准备大厅"
		}
	case "room.approve":
		if r.Action == nil {
			return errors.New("当前没有待确认申请")
		}
		if err := checkAction(raw, r.Action.ID); err != nil {
			return err
		}
		if seat < 0 || r.Action.Eligible[seat] != c.UID() {
			return errors.New("只有申请时在线的原牌手可以确认")
		}
		r.Action.Votes[seat] = true
	case "room.cancel":
		if r.Action == nil {
			return errors.New("当前没有待确认申请")
		}
		if err := checkAction(raw, r.Action.ID); err != nil {
			return err
		}
		if seat < 0 && r.Action.Applicant != c.UID() {
			return errors.New("只有原牌手或申请者可以取消")
		}
		r.cancelAction("房间申请已取消")
		return nil
	default:
		return errors.New("不支持的房间操作")
	}
	return r.completeAction()
}
func checkAction(raw json.RawMessage, id string) error {
	var p struct {
		ID string `json:"actionId"`
	}
	if err := decode(raw, &p); err != nil {
		return err
	}
	if p.ID != id {
		return errors.New("申请已变化，请查看当前申请后重新确认")
	}
	return nil
}

func (r *room) completeAction() error {
	a := r.Action
	if a == nil {
		return nil
	}
	for i, uid := range a.Eligible {
		if uid != "" {
			if r.Game.Seats[i].UID != uid || r.clients[uid] == nil {
				return errors.New("在线牌手已变化，请重新申请")
			}
			if !a.Votes[i] {
				return nil
			}
		}
	}
	if a.Kind == "replace" {
		target := r.Game.Seats[a.Seat]
		if r.clients[target.UID] != nil || r.clients[a.Applicant] == nil || r.Game.SeatOf(a.Applicant) >= 0 {
			return errors.New("座位或申请者状态已变化，请重新申请")
		}
		r.Game.Seats[a.Seat] = Seat{UID: a.Applicant, Name: a.Name}
		r.Game.Notice = "在线牌手已全部同意，" + a.Name + "接替离线座位并继续当前牌局"
	} else {
		seats := r.Game.Seats
		for i, s := range seats {
			if !s.IsBot && r.clients[s.UID] == nil {
				seats[i] = Seat{}
			} else {
				seats[i].Ready = false
			}
		}
		version := r.Game.Version
		record := r.Game.RecordEnabled
		r.Game = NewGame()
		r.Game.RecordEnabled = record
		r.Game.Seats = seats
		r.Game.Version = version
		r.Game.Notice = "在线牌手已全部同意结束本场，级数重置为2，离线座位已释放"
	}
	r.Action = nil
	return nil
}
