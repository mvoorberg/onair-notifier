// Package debounce turns a flickering raw signal into a steady one: the output
// follows the input only after the input has held its new value for a while.
package debounce

import (
	"sync"
	"time"
)

// Debouncer reports a change to OnChange once the raw value has stayed put
// for On (going true) or Off (going false). A raw value that flips back
// before then is never reported.
type Debouncer struct {
	On, Off  time.Duration
	OnChange func(bool)

	mu    sync.Mutex
	raw   bool
	out   bool
	gen   uint64 // bumped on every raw change, so a stale timer does nothing
	timer *time.Timer
}

// Set records the latest raw value.
func (d *Debouncer) Set(raw bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if raw == d.raw {
		return
	}
	d.raw = raw
	d.gen++
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if raw == d.out {
		return // flipped back before the change was reported
	}
	delay := d.Off
	if raw {
		delay = d.On
	}
	gen := d.gen
	d.timer = time.AfterFunc(delay, func() { d.fire(gen) })
}

// Value is the current steady (reported) value.
func (d *Debouncer) Value() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.out
}

func (d *Debouncer) fire(gen uint64) {
	d.mu.Lock()
	if gen != d.gen || d.out == d.raw {
		d.mu.Unlock()
		return
	}
	d.out = d.raw
	out := d.out
	d.timer = nil
	d.mu.Unlock()
	if d.OnChange != nil {
		d.OnChange(out)
	}
}
