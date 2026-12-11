package remotelog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type sink struct {
	mu     sync.Mutex
	events []map[string]any
	ctype  string
}

func (s *sink) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var ev map[string]any
	json.NewDecoder(r.Body).Decode(&ev)
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.ctype = r.Header.Get("Content-Type")
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func TestSendMergesFields(t *testing.T) {
	s := &sink{}
	srv := httptest.NewServer(s)
	defer srv.Close()

	l := New(srv.URL, map[string]any{"app": "onair-notifier", "os": "windows", "level": 99})
	l.Send(Error, "detect failed", map[string]any{"error": "boom"})
	l.Flush(5 * time.Second)

	if len(s.events) != 1 {
		t.Fatalf("got %d events, want 1", len(s.events))
	}
	ev := s.events[0]
	for k, want := range map[string]any{"app": "onair-notifier", "os": "windows", "level": float64(Error), "message": "detect failed", "error": "boom"} {
		if ev[k] != want {
			t.Errorf("%s = %v, want %v", k, ev[k], want)
		}
	}
	if _, err := time.Parse(time.RFC3339Nano, ev["created"].(string)); err != nil {
		t.Errorf("created: %v", err)
	}
	if s.ctype != "application/json" {
		t.Errorf("Content-Type = %q", s.ctype)
	}
}

func TestRateLimit(t *testing.T) {
	s := &sink{}
	srv := httptest.NewServer(s)
	defer srv.Close()

	l := New(srv.URL, nil)
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	for i := 0; i < MaxPerHour+5; i++ {
		l.Send(Warn, "flap", nil)
		l.Flush(5 * time.Second) // keep the queue from filling
	}
	if len(s.events) != MaxPerHour {
		t.Fatalf("sent %d in an hour, want %d", len(s.events), MaxPerHour)
	}

	now = now.Add(time.Hour)
	l.Send(Warn, "later", nil)
	l.Flush(5 * time.Second)
	last := s.events[len(s.events)-1]
	if last["message"] != "later" || last["droppedBefore"] != float64(5) {
		t.Errorf("next hour's event = %v, want message later with droppedBefore 5", last)
	}
}

func TestDisabled(t *testing.T) {
	if URL("") != "" {
		t.Fatal("URL with no key should be empty")
	}
	l := New(URL(""), nil)
	if l != nil {
		t.Fatal("no URL should give a nil logger")
	}
	l.Send(Info, "nothing", nil) // must not panic
	l.Flush(time.Millisecond)
}
