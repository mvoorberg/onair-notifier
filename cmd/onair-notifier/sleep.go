package main

import (
	"time"

	"github.com/mvoorberg/onair-notifier/internal/remotelog"
)

// The notifier notes when the computer wakes from sleep, so the failures that
// often follow a wake explain themselves in the log. It checks the wall clock
// every wakeTick (and before each check-in); a jump of more than wakeGap since
// the last look means the process was frozen, which in practice is sleep.
//
// It reads the wall clock, not Go's monotonic one: on macOS and Linux the
// monotonic clock stops during sleep, but on Windows it keeps going, so only
// the wall clock shows the gap everywhere. A clock changed by hand would show
// up too; that is rare enough to live with.
const (
	wakeTick = 10 * time.Second
	wakeGap  = time.Minute
)

// slept is how long the computer seems to have slept between two looks at the
// wall clock, or 0 if it didn't.
func slept(last, now time.Time) time.Duration {
	gap := now.Round(0).Sub(last.Round(0)) // Round(0) drops the monotonic reading
	if gap < wakeGap {
		return 0
	}
	return gap
}

// wakeLoop looks at the clock every wakeTick for as long as the app runs.
func (a *app) wakeLoop() {
	t := time.NewTicker(wakeTick)
	for range t.C {
		a.checkWake()
	}
}

// checkWake logs a wake if the clock has jumped since the last look.
func (a *app) checkWake() {
	now := time.Now()
	a.mu.Lock()
	last := a.lastLook
	a.lastLook = now
	a.mu.Unlock()
	if last.IsZero() {
		return
	}
	if d := slept(last, now); d > 0 {
		report(remotelog.Info, "woke after about %s asleep", roundSleep(d))
	}
}

// roundSleep rounds a sleep for the log: to the minute past an hour, else to
// the second.
func roundSleep(d time.Duration) time.Duration {
	if d >= time.Hour {
		return d.Round(time.Minute)
	}
	return d.Round(time.Second)
}
