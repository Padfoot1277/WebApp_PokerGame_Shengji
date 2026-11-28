package room

import (
	"os"
	"path/filepath"
	"time"

	"github.com/ncruces/go-sqlite3"
)

// HasRoom only checks existence; it never loads a room or refreshes its expiry.
func (m *Manager) HasRoom(id string) (bool, error) {
	m.mu.Lock()
	_, live := m.rooms[id]
	m.mu.Unlock()
	if live {
		return true, nil
	}
	path := filepath.Join(dataDir(), "rooms.sqlite")
	if _, err := os.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			return false, err
		}
	} else {
		db, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
		if err != nil {
			return false, err
		}
		defer db.Close()
		stmt, _, err := db.Prepare("SELECT signal FROM rooms WHERE room=?")
		if err != nil {
			return false, err
		}
		defer stmt.Close()
		if err = stmt.BindText(1, id); err != nil {
			return false, err
		}
		if stmt.Step() {
			return time.Since(time.Unix(stmt.ColumnInt64(0), 0)) < roomTTL, nil
		}
		if err = stmt.Err(); err != nil {
			return false, err
		}
	}
	info, err := os.Stat(roomPath(id))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return time.Since(info.ModTime()) < roomTTL, nil
}
