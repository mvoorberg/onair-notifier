package debounce

import (
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu  sync.Mutex
	got []bool
}

func (r *recorder) add(v bool) {
	r.mu.Lock()
	r.got = append(r.got, v)
	r.mu.Unlock()
}

func (r *recorder) values() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]bool(nil), r.got...)
}

func newDebouncer(r *recorder) *Debouncer {
	return &Debouncer{On: 40 * time.Millisecond, Off: 120 * time.Millisecond, OnChange: r.add}
}

func equal(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestOnAfterSettle(t *testing.T) {
	r := &recorder{}
	d := newDebouncer(r)
	d.Set(true)
	time.Sleep(20 * time.Millisecond)
	if d.Value() {
		t.Fatal("turned on before the settle time")
	}
	time.Sleep(60 * time.Millisecond)
	if !d.Value() || !equal(r.values(), []bool{true}) {
		t.Fatalf("want on once, got %v", r.values())
	}
}

func TestBlipIgnored(t *testing.T) {
	r := &recorder{}
	d := newDebouncer(r)
	d.Set(true)
	time.Sleep(10 * time.Millisecond)
	d.Set(false)
	time.Sleep(100 * time.Millisecond)
	if len(r.values()) != 0 {
		t.Fatalf("a short blip was reported: %v", r.values())
	}
}

func TestOffGraceBridgesAGap(t *testing.T) {
	r := &recorder{}
	d := newDebouncer(r)
	d.Set(true)
	time.Sleep(60 * time.Millisecond) // on
	d.Set(false)                      // e.g. switching headsets
	time.Sleep(50 * time.Millisecond)
	d.Set(true)
	time.Sleep(200 * time.Millisecond)
	if !equal(r.values(), []bool{true}) {
		t.Fatalf("a short gap turned it off: %v", r.values())
	}
}

func TestOffAfterGrace(t *testing.T) {
	r := &recorder{}
	d := newDebouncer(r)
	d.Set(true)
	time.Sleep(60 * time.Millisecond)
	d.Set(false)
	time.Sleep(160 * time.Millisecond)
	if d.Value() || !equal(r.values(), []bool{true, false}) {
		t.Fatalf("want on then off, got %v", r.values())
	}
}

func TestRepeatedSetsDoNotRestartTheClock(t *testing.T) {
	r := &recorder{}
	d := newDebouncer(r)
	d.Set(true)
	for i := 0; i < 6; i++ {
		time.Sleep(10 * time.Millisecond)
		d.Set(true) // the poll re-reporting the same value
	}
	time.Sleep(20 * time.Millisecond)
	if !d.Value() {
		t.Fatal("repeating the same value delayed the change")
	}
}
