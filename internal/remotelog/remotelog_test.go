package remotelog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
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

	l := New(srv.URL, map[string]any{"app": "onair-notifier", "host": "desk", "level": 99})
	l.Send(Error, "detect failed", map[string]any{"error": "boom"})
	l.Flush(5 * time.Second)

	if len(s.events) != 1 {
		t.Fatalf("got %d events, want 1", len(s.events))
	}
	ev := s.events[0]
	for k, want := range map[string]any{"app": "onair-notifier", "host": "desk", "level": float64(Error), "message": "detect failed", "error": "boom"} {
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
	if want := "later (5 earlier events not sent)"; last["message"] != want {
		t.Errorf("next hour's message = %v, want %q", last["message"], want)
	}
}

func TestSendKeepsToAttributes(t *testing.T) {
	s := &sink{}
	srv := httptest.NewServer(s)
	defer srv.Close()

	long := strings.Repeat("x", 300)
	l := New(srv.URL, map[string]any{"pid": 1234, "version": "1.2.3"})
	l.Send(Info, "hi", map[string]any{"event": long, "stack": long, "item": "about"})
	l.Flush(5 * time.Second)

	ev := s.events[0]
	for _, k := range []string{"version", "item"} {
		if _, ok := ev[k]; ok {
			t.Errorf("sent %q, which LogMonster doesn't store", k)
		}
	}
	if ev["pid"] != "1234" {
		t.Errorf("pid = %#v, want the string 1234", ev["pid"])
	}
	if n := utf8.RuneCountInString(ev["event"].(string)); n != 255 {
		t.Errorf("event is %d characters, want cut to 255", n)
	}
	if ev["stack"] != long {
		t.Errorf("stack was cut; text attributes have no limit")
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
