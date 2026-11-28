package guandan

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"upgrade-lan/internal/transport"
)

func TestRoomDiscoveryIsReadOnlyAndSupportsExistingRooms(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	m := NewManager()
	r := &room{savedRoom: savedRoom{Game: NewGame(), Updated: time.Now()}, clients: map[string]transport.Client{}}
	m.rooms["legacy"] = r
	must(t, m.save("saved", r))
	handler := m.RoomTypeHandler(func(id string) (bool, error) { return id == "older-upgrade" || id == "S-ABCDE", nil })
	for _, tc := range []struct{ code, game string }{{"G-ABCDE", "guandan"}, {"S-ABCDE", "upgrade"}, {"legacy", "guandan"}, {"saved", "guandan"}, {"older-upgrade", "upgrade"}} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/api/rooms/type?room="+tc.code, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"game":"`+tc.game+`"`) {
			t.Fatalf("%s: %s", tc.code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "hands") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("discovery exposed or cached private state")
		}
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/rooms/type?room=G-WRONG", nil))
	if !strings.Contains(w.Body.String(), `"exists":false`) {
		t.Fatal("missing room reported as available")
	}
	if len(m.rooms) != 1 {
		t.Fatal("discovery created a room")
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"POST", "/api/rooms/type?room=legacy", 405}, {"GET", "/api/rooms/type", 400}} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatal("invalid request accepted")
		}
	}
}
