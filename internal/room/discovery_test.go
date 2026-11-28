package room

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoomLookupDoesNotCreateRoomsAndReadsSavedRoom(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	if exists, err := m.HasRoom("missing"); err != nil || exists {
		t.Fatalf("missing lookup: %v %v", exists, err)
	}
	if _, err := os.Stat(filepath.Join(dataDir(), "rooms.sqlite")); !os.IsNotExist(err) {
		t.Fatal("lookup created a database")
	}
	r := NewRoom("existing")
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	if exists, err := m.HasRoom("existing"); err != nil || !exists {
		t.Fatalf("saved lookup: %v %v", exists, err)
	}
	if len(m.rooms) != 0 {
		t.Fatal("lookup loaded room into memory")
	}
	db, err := openStore()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE rooms SET signal=? WHERE room=?", time.Now().Add(-25*time.Hour).Unix(), "existing"); err != nil {
		t.Fatal(err)
	}
	if exists, err := m.HasRoom("existing"); err != nil || exists {
		t.Fatalf("expired lookup: %v %v", exists, err)
	}
}
