package lobby

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"upgrade-lan/internal/transport"
)

type Backend interface {
	OnConnect(transport.Client)
	OnDisconnect(transport.Client)
	OnMessage(transport.Client, string, json.RawMessage, string)
}
type meta struct {
	Owner string
	Name  string
	Game  string
}
type table struct {
	mu sync.Mutex
	meta
	clients map[transport.Client]*proxy
	phase   string
	ready   bool
	seats   map[string]int
	reset   bool
	updated time.Time
}
type Manager struct {
	mu       sync.Mutex
	tables   map[string]*table
	backends map[string]Backend
	exists   map[string]func(string) (bool, error)
	dir      string
}

func New(upgrade, guandan Backend, uExists, gExists func(string) (bool, error)) *Manager {
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	return &Manager{tables: map[string]*table{}, backends: map[string]Backend{"upgrade": upgrade, "guandan": guandan}, exists: map[string]func(string) (bool, error){"upgrade": uExists, "guandan": gExists}, dir: filepath.Join(dir, "lobbies")}
}
func (m *Manager) path(id string) string {
	s := sha256.Sum256([]byte(id))
	return filepath.Join(m.dir, hex.EncodeToString(s[:])+".json")
}
func (m *Manager) save(id string, t *table) error {
	if err := os.MkdirAll(m.dir, 0700); err != nil {
		return err
	}
	raw, _ := json.Marshal(t.meta)
	f, err := os.CreateTemp(m.dir, "lobby-*.tmp")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err = f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(path, m.path(id))
}
func (m *Manager) detect(id string) (meta, bool, error) {
	var saved meta
	if raw, err := os.ReadFile(m.path(id)); err == nil {
		if json.Unmarshal(raw, &saved) != nil {
			return meta{}, false, errors.New("invalid lobby")
		}
		if check := m.exists[saved.Game]; check != nil {
			ok, err := check(id)
			if err != nil {
				return meta{}, false, err
			}
			if ok {
				return saved, true, nil
			}
		}
	} else if !os.IsNotExist(err) {
		return meta{}, false, err
	}
	for _, game := range []string{"guandan", "upgrade"} {
		ok, err := m.exists[game](id)
		if err != nil {
			return meta{}, false, err
		}
		if ok {
			return meta{Game: game}, true, nil
		}
	}
	return meta{Game: "upgrade"}, false, nil
}

type router struct {
	m    *Manager
	game string
}

func (m *Manager) Router(game string) *router     { return &router{m, game} }
func (r *router) OnConnect(c transport.Client)    { r.m.connect(c, r.game) }
func (r *router) OnDisconnect(c transport.Client) { r.m.disconnect(c) }
func (r *router) OnMessage(c transport.Client, typ string, raw json.RawMessage, id string) {
	r.m.message(c, typ, raw, id)
}
func token(c transport.Client) string {
	if v, ok := c.(interface{ Token() string }); ok {
		return v.Token()
	}
	return ""
}
func name(c transport.Client) string {
	if v, ok := c.(interface{ Name() string }); ok {
		return v.Name()
	}
	return "牌友"
}
func redirect(c transport.Client, game string) {
	_ = c.SendJSON(map[string]any{"type": "room.redirect", "game": game, "token": token(c)})
}
func (m *Manager) connect(c transport.Client, requested string) {
	m.mu.Lock()
	t := m.tables[c.RoomID()]
	if t == nil {
		if len(m.tables) >= 256 {
			m.mu.Unlock()
			_ = c.Close()
			return
		}
		saved, _, err := m.detect(c.RoomID())
		if err != nil {
			m.mu.Unlock()
			_ = c.Close()
			return
		}
		t = &table{meta: saved, clients: map[transport.Client]*proxy{}, seats: map[string]int{}, phase: "lobby"}
		m.tables[c.RoomID()] = t
	}
	m.mu.Unlock()
	t.mu.Lock()
	t.updated = time.Now()
	if t.Owner == "" {
		t.Owner = c.UID()
		t.Name = name(c)
	}
	if err := m.save(c.RoomID(), t); err != nil {
		t.mu.Unlock()
		_ = c.Close()
		return
	}
	if requested != t.Game {
		game := t.Game
		t.mu.Unlock()
		redirect(c, game)
		return
	}
	p := &proxy{Client: c, table: t, m: m, game: t.Game, initial: c.UID(), seat: -1}
	p.active.Store(true)
	t.clients[c] = p
	seat, migrate := t.seats[c.UID()]
	delete(t.seats, c.UID())
	reset := t.reset
	t.reset = false
	t.mu.Unlock()
	backend := m.backends[p.game]
	backend.OnConnect(p)
	if reset {
		backend.OnMessage(p, "room.reset_lobby", json.RawMessage(`{}`), "lobby-reset:"+time.Now().String())
	}
	if migrate && seat >= 0 {
		raw, _ := json.Marshal(map[string]int{"seat": seat})
		backend.OnMessage(p, "room.sit", raw, "lobby-seat:"+time.Now().String())
	}
}
func (m *Manager) find(c transport.Client) *table {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tables[c.RoomID()]
}
func (m *Manager) disconnect(c transport.Client) {
	t := m.find(c)
	if t == nil {
		return
	}
	t.mu.Lock()
	p := t.clients[c]
	delete(t.clients, c)
	t.mu.Unlock()
	if p != nil {
		p.active.Store(false)
		m.backends[p.game].OnDisconnect(p)
	}
}
func ack(c transport.Client, id string, ok bool, message string) {
	_ = c.SendJSON(map[string]any{"type": "ack", "reqId": id, "ok": ok, "message": message, "code": "ROOM_SETTINGS", "version": 0})
}
func (m *Manager) message(c transport.Client, typ string, raw json.RawMessage, id string) {
	t := m.find(c)
	if t == nil {
		return
	}
	t.mu.Lock()
	p := t.clients[c]
	if p == nil || !p.active.Load() {
		t.mu.Unlock()
		return
	}
	t.updated = time.Now()
	settings := typ == "room.configure" || typ == "room.add_bot" || typ == "room.remove_bot"
	if typ == "room.reset_lobby" || typ == "room.set_record" {
		t.mu.Unlock()
		ack(c, id, false, "不支持的请求")
		return
	}
	if settings && c.UID() != t.Owner {
		t.mu.Unlock()
		ack(c, id, false, "只有房主可以设置玩法、机器人和记牌器")
		return
	}
	if settings && t.phase != "lobby" {
		t.mu.Unlock()
		ack(c, id, false, "只能在开局前修改房间设置")
		return
	}
	if typ == "room.configure" {
		var config struct {
			Game   string `json:"game"`
			Record *bool  `json:"recordEnabled"`
		}
		if json.Unmarshal(raw, &config) != nil {
			t.mu.Unlock()
			ack(c, id, false, "设置格式错误")
			return
		}
		if config.Game != "" && config.Game != t.Game {
			if t.ready {
				t.mu.Unlock()
				ack(c, id, false, "请先取消准备，再切换玩法")
				return
			}
			if m.backends[config.Game] == nil {
				t.mu.Unlock()
				ack(c, id, false, "未知玩法")
				return
			}
			old := t.meta
			t.Game = config.Game
			if err := m.save(c.RoomID(), t); err != nil {
				t.meta = old
				t.mu.Unlock()
				ack(c, id, false, "保存设置失败")
				return
			}
			members := []*proxy{}
			for client, member := range t.clients {
				t.seats[client.UID()] = member.seat
				member.active.Store(false)
				members = append(members, member)
			}
			t.clients = map[transport.Client]*proxy{}
			t.reset = true
			target := t.Game
			t.mu.Unlock()
			ack(c, id, true, "")
			for _, member := range members {
				m.backends[member.game].OnDisconnect(member)
				redirect(member.Client, target)
			}
			return
		}
		if config.Record != nil {
			if t.Game == "guandan" {
				t.mu.Unlock()
				ack(c, id, false, "掼蛋记牌器尚未实现")
				return
			}
			t.mu.Unlock()
			m.backends[p.game].OnMessage(p, "room.set_record", raw, id)
			return
		}
		t.mu.Unlock()
		ack(c, id, true, "")
		return
	}
	if settings && t.Game == "guandan" {
		t.mu.Unlock()
		ack(c, id, false, "掼蛋机器人尚未实现")
		return
	}
	if typ == "room.ready" || typ == "game.ready" {
		t.ready = true
	}
	t.mu.Unlock()
	m.backends[p.game].OnMessage(p, typ, raw, id)
}

type proxy struct {
	transport.Client
	table   *table
	m       *Manager
	game    string
	initial string
	seat    int
	active  atomic.Bool
}

func (p *proxy) Name() string  { return name(p.Client) }
func (p *proxy) Token() string { return token(p.Client) }
func (p *proxy) RecoverSeat(uid string) bool {
	if c, ok := p.Client.(interface{ RecoverSeat(string) bool }); ok {
		return c.RecoverSeat(uid)
	}
	return false
}
func (p *proxy) RecordEnabled() bool { return false }
func (p *proxy) Done() <-chan struct{} {
	if c, ok := p.Client.(interface{ Done() <-chan struct{} }); ok {
		return c.Done()
	}
	return nil
}
func (p *proxy) SendJSON(value any) error {
	if !p.active.Load() {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var msg map[string]any
	if json.Unmarshal(raw, &msg) != nil {
		return errors.New("invalid message")
	}
	if msg["type"] == "ack" {
		if id, ok := msg["reqId"].(string); ok && (len(id) > 11 && id[:11] == "lobby-seat:" || len(id) > 12 && id[:12] == "lobby-reset:") {
			return nil
		}
	}
	if msg["type"] == "snapshot" {
		state, ok := msg["state"].(map[string]any)
		if ok {
			p.table.mu.Lock()
			if !p.active.Load() {
				p.table.mu.Unlock()
				return nil
			}
			if p.table.Owner == p.initial && p.UID() != p.initial {
				p.table.Owner = p.UID()
				_ = p.m.save(p.RoomID(), p.table)
			}
			p.table.phase, _ = state["phase"].(string)
			p.table.ready = false
			if seats, ok := state["seats"].([]any); ok {
				for _, seat := range seats {
					if s, ok := seat.(map[string]any); ok && s["ready"] == true {
						p.table.ready = true
					}
				}
			}
			if seat, ok := state["mySeat"].(float64); ok {
				p.seat = int(seat)
			}
			state["isHost"] = p.table.Owner == p.UID()
			state["hostName"] = p.table.Name
			state["gameType"] = p.game
			p.table.mu.Unlock()
		}
	}
	return p.Client.SendJSON(msg)
}
func (m *Manager) TypeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "method", 405)
		return
	}
	id := r.URL.Query().Get("room")
	if id == "" || len([]rune(id)) > 32 {
		http.Error(w, "room", 400)
		return
	}
	t := m.find(&lookupClient{id: id})
	var game string
	exists := false
	if t != nil {
		t.mu.Lock()
		game = t.Game
		exists = true
		t.mu.Unlock()
	} else {
		saved, ok, err := m.detect(id)
		if err != nil {
			http.Error(w, "lookup", 503)
			return
		}
		game = saved.Game
		exists = ok
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"game": game, "exists": exists})
}

type lookupClient struct{ id string }

func (m *Manager) Cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, t := range m.tables {
		t.mu.Lock()
		idle := len(t.clients) == 0 && time.Since(t.updated) > 30*time.Minute
		t.mu.Unlock()
		if idle {
			delete(m.tables, id)
		}
	}
}

func (c *lookupClient) RoomID() string     { return c.id }
func (c *lookupClient) UID() string        { return "" }
func (c *lookupClient) Close() error       { return nil }
func (c *lookupClient) SendJSON(any) error { return nil }
