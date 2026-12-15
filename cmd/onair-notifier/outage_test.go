package main

import (
	"testing"
	"time"
)

func TestOutage(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 7, 3, 0, 0, time.UTC)
	var o outage

	if d := o.end(t0); d != 0 {
		t.Fatalf("end with no outage = %v, want 0", d)
	}
	if begins, warn := o.fail(t0); !begins || warn {
		t.Fatalf("first failure = %v, %v; want begins only", begins, warn)
	}
	if begins, warn := o.fail(t0.Add(30 * time.Second)); begins || warn {
		t.Fatalf("failure at 30s = %v, %v; want neither", begins, warn)
	}
	if begins, warn := o.fail(t0.Add(outageWarn)); begins || !warn {
		t.Fatalf("failure at outageWarn = %v, %v; want warn", begins, warn)
	}
	if begins, warn := o.fail(t0.Add(10 * time.Minute)); begins || warn {
		t.Fatalf("later failure = %v, %v; want no second warning", begins, warn)
	}
	if d := o.end(t0.Add(11 * time.Minute)); d != 11*time.Minute {
		t.Fatalf("end = %v, want 11m", d)
	}
	if begins, _ := o.fail(t0.Add(time.Hour)); !begins {
		t.Fatal("a failure after an answer should begin a new outage")
	}
}

func TestSlept(t *testing.T) {
	t0 := time.Now()
	if d := slept(t0, t0.Add(wakeTick+2*time.Second)); d != 0 {
		t.Errorf("a late tick counted as sleep: %v", d)
	}
	if d := slept(t0, t0.Add(47*time.Minute)); d != 47*time.Minute {
		t.Errorf("slept = %v, want 47m", d)
	}
	// A wall-clock jump that the monotonic clock doesn't see still counts, as
	// it must on macOS, where the monotonic clock stops during sleep.
	wall := time.Unix(t0.Unix()+3600, 0) // no monotonic reading
	if d := slept(t0, wall); d < 59*time.Minute {
		t.Errorf("slept across a wall jump = %v, want about 1h", d)
	}
	if got := roundSleep(47*time.Minute + 12500*time.Millisecond); got != 47*time.Minute+13*time.Second {
		t.Errorf("roundSleep = %v", got)
	}
	if got := roundSleep(8*time.Hour + 12*time.Minute + 40*time.Second); got != 8*time.Hour+13*time.Minute {
		t.Errorf("roundSleep = %v", got)
	}
}
