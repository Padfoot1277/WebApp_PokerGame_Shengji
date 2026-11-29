package guandan

import (
	"encoding/json"
	"fmt"
	"log"
	"time"
)

// botMove uses only this seat's hand and the public target. Templates keep
// enumeration bounded; the same rules used for human plays validate each move.

func botReturn(g *Game, seat int) int {
	best := g.Hands[seat][0]
	for _, c := range g.Hands[seat] {
		if c.Rank < best.Rank || c.Rank == best.Rank && c.ID < best.ID {
			best = c
		}
	}
	return best.ID
}

func (r *room) humanPresent() bool {
	for _, s := range r.Game.Seats {
		if !s.IsBot && r.clients[s.UID] != nil {
			return true
		}
	}
	return false
}
func (r *room) botNeeded() bool {
	if !r.humanPresent() {
		return false
	}
	g := &r.Game
	if g.Phase == "play" {
		return g.Turn >= 0 && g.Seats[g.Turn].IsBot
	}
	if g.Phase == "tribute" {
		for _, t := range g.Tributes {
			if !t.Submitted && g.Seats[t.From].IsBot {
				return true
			}
		}
		return false
	}
	if g.Phase == "return" {
		for _, t := range g.Tributes {
			if t.Returned == nil && g.Seats[t.To].IsBot {
				return true
			}
		}
		return false
	}
	if g.Phase == "lobby" || g.Phase == "settle" || g.Phase == "over" {
		hasBot := false
		allReady := true
		for _, s := range g.Seats {
			if s.IsBot {
				hasBot = true
				if !s.Ready {
					return true
				}
			}
			if s.UID == "" || !s.Ready || !s.IsBot && r.clients[s.UID] == nil {
				allReady = false
			}
		}
		return hasBot && allReady
	}
	return false
}
func (r *room) botStep() error {
	g := &r.Game
	switch g.Phase {
	case "lobby", "settle", "over":
		changed := false
		for i, s := range g.Seats {
			if s.IsBot && !s.Ready {
				g.Seats[i].Ready = true
				changed = true
			}
		}
		if changed {
			return nil
		}
		if g.Phase == "over" {
			seats, version, record := g.Seats, g.Version, g.RecordEnabled
			*g = NewGame()
			g.Seats = seats
			g.Version = version
			g.RecordEnabled = record
		}
		return g.Deal()
	case "tribute":
		for _, t := range g.Tributes {
			if !t.Submitted && g.Seats[t.From].IsBot {
				return g.GiveTribute(t.From, []int{g.largestTribute(t.From).ID})
			}
		}
	case "return":
		for _, t := range g.Tributes {
			if t.Returned == nil && g.Seats[t.To].IsBot {
				return g.Return(t.To, []int{botReturn(g, t.To)})
			}
		}
	case "play":
		ids, key := botMove(g, g.Turn)
		if len(ids) == 0 {
			return g.Pass(g.Turn)
		}
		return g.Play(g.Turn, ids, key)
	}
	return fmt.Errorf("no bot action")
}

// One delayed action per room; stale callbacks never act on a reloaded room.
func (m *Manager) scheduleBot(id string, r *room) {
	if r.botScheduled || !r.botNeeded() {
		return
	}
	r.botScheduled = true
	time.AfterFunc(500*time.Millisecond, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.rooms[id] != r {
			return
		}
		if !r.botNeeded() {
			r.botScheduled = false
			return
		}
		var ids []int
		var key string
		playing := r.Game.Phase == "play"
		if playing {
			// Search on a detached snapshot. Other rooms and human commands must
			// not wait for a full-information rollout under the manager lock.
			version := r.Game.Version
			raw, _ := json.Marshal(r.Game)
			var state Game
			_ = json.Unmarshal(raw, &state)
			m.mu.Unlock()
			ids, key = botMove(&state, state.Turn)
			m.mu.Lock()
			if m.rooms[id] != r {
				return
			}
			if r.Game.Version != version || !r.botNeeded() || r.Game.Phase != "play" || r.Game.Turn != state.Turn {
				r.botScheduled = false
				m.scheduleBot(id, r)
				return
			}
		}
		r.botScheduled = false
		before, _ := json.Marshal(r.savedRoom)
		var err error
		if playing {
			if len(ids) == 0 {
				err = r.Game.Pass(r.Game.Turn)
			} else {
				err = r.Game.Play(r.Game.Turn, ids, key)
			}
		} else {
			err = r.botStep()
		}
		if err == nil {
			r.Game.Version++
			err = m.save(id, r)
		}
		if err != nil {
			var saved savedRoom
			_ = json.Unmarshal(before, &saved)
			r.savedRoom = saved
			log.Printf("guandan bot stopped: %v", err)
			return
		}
		m.broadcast(id, r)
	})
}
