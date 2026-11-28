package guandan

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"
)

func (m *Manager) HasRoom(id string) (bool, error) {
	m.mu.Lock()
	r := m.rooms[id]
	live := r != nil && time.Since(r.Updated) < 24*time.Hour
	m.mu.Unlock()
	if live {
		return true, nil
	}
	info, err := os.Stat(m.path(id))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return time.Since(info.ModTime()) < 24*time.Hour, nil
}

// Discovery never creates a room. Joining a mistyped code must not make an
// empty room that looks like the friend's room.
func (m *Manager) RoomTypeHandler(upgradeExists func(string) (bool, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("room"))
		if id == "" || len([]rune(id)) > 32 {
			http.Error(w, "invalid room", http.StatusBadRequest)
			return
		}
		game := "upgrade"
		exists := false
		if !strings.HasPrefix(strings.ToUpper(id), "S-") {
			m.mu.Lock()
			room := m.rooms[id]
			exists = room != nil && time.Since(room.Updated) < 24*time.Hour
			m.mu.Unlock()
			if !exists {
				if info, err := os.Stat(m.path(id)); err == nil && time.Since(info.ModTime()) < 24*time.Hour {
					exists = true
				}
			}
			if exists {
				game = "guandan"
			}
		}
		if !exists && !strings.HasPrefix(strings.ToUpper(id), "G-") {
			var err error
			exists, err = upgradeExists(id)
			if err != nil {
				http.Error(w, "room lookup failed", http.StatusServiceUnavailable)
				return
			}
		}
		if strings.HasPrefix(strings.ToUpper(id), "G-") {
			game = "guandan"
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"game": game, "exists": exists})
	}
}
