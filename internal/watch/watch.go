// Package watch turns the detector's per-device events into one debounced
// answer: is this computer on a call?
package watch

import (
	"sort"
	"sync"
	"time"

	"github.com/mvoorberg/onair-notifier/internal/debounce"
	"github.com/mvoorberg/onair-notifier/internal/detect"
)

// Mode says which devices count as a call.
type Mode string

const (
	MicOrCamera Mode = "mic-or-camera"
	CameraOnly  Mode = "camera"
)

// Valid reports whether m is a known mode.
func (m Mode) Valid() bool { return m == MicOrCamera || m == CameraOnly }

// Device is one microphone or camera and whether something is using it.
type Device struct {
	Kind  detect.Kind
	Name  string
	InUse bool
}

// Watcher tracks every device and reports, after debouncing, whether the ones
// that count under the current mode are in use.
type Watcher struct {
	mu      sync.Mutex
	mode    Mode
	devices map[string]*Device
	deb     *debounce.Debouncer
	changed func() // called after any device or mode change, for the menu
}

// New makes a Watcher. onCall gets the debounced answer; changed (may be nil)
// is called whenever the device list or mode changes, before debouncing.
func New(mode Mode, on, off time.Duration, onCall func(bool), changed func()) *Watcher {
	if !mode.Valid() {
		mode = MicOrCamera
	}
	return &Watcher{
		mode:    mode,
		devices: map[string]*Device{},
		deb:     &debounce.Debouncer{On: on, Off: off, OnChange: onCall},
		changed: changed,
	}
}

// Run applies events until the channel closes.
func (w *Watcher) Run(events <-chan detect.Event) {
	for e := range events {
		w.Handle(e)
	}
}

// Handle applies one event.
func (w *Watcher) Handle(e detect.Event) {
	w.mu.Lock()
	key := e.Key()
	dev, known := w.devices[key]
	inUse := e.InUse && !e.Err
	switch {
	case e.Source == detect.Removed:
		delete(w.devices, key)
	case e.Source == detect.Poll && !known:
		// A poll can race a removal: don't bring back a device the listener
		// just said is gone. A real new device arrives through the listener.
	case known:
		dev.InUse = inUse
		if e.Name != "" {
			dev.Name = e.Name
		}
	default:
		w.devices[key] = &Device{Kind: e.Kind, Name: e.Name, InUse: inUse}
	}
	w.update()
}

// SetMode changes which devices count, effective at once (still debounced).
func (w *Watcher) SetMode(m Mode) {
	if !m.Valid() {
		return
	}
	w.mu.Lock()
	w.mode = m
	w.update()
}

// Mode is the current mode.
func (w *Watcher) Mode() Mode {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.mode
}

// OnCall is the debounced answer.
func (w *Watcher) OnCall() bool { return w.deb.Value() }

// InUse lists the devices in use that count under the current mode, cameras first.
func (w *Watcher) InUse() []Device {
	w.mu.Lock()
	defer w.mu.Unlock()
	var list []Device
	for _, d := range w.devices {
		if w.counts(d) {
			list = append(list, *d)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Kind != list[j].Kind {
			return list[i].Kind == detect.Camera
		}
		return list[i].Name < list[j].Name
	})
	return list
}

// AnyInUse reports whether any microphone or camera is in use now, whatever the
// mode and before debouncing. When a call ends with none in use, it was hung up,
// rather than set aside by a switch to camera only.
func (w *Watcher) AnyInUse() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, d := range w.devices {
		if d.InUse {
			return true
		}
	}
	return false
}

func (w *Watcher) counts(d *Device) bool {
	return d.InUse && (d.Kind == detect.Camera || w.mode == MicOrCamera)
}

// update is called with mu held, and unlocks it.
func (w *Watcher) update() {
	raw := false
	for _, d := range w.devices {
		if w.counts(d) {
			raw = true
			break
		}
	}
	w.mu.Unlock()
	w.deb.Set(raw)
	if w.changed != nil {
		w.changed()
	}
}
