// Package detect reports whether this computer's microphones and cameras are in
// use by any app. It never opens a device, so it never hears or sees anything:
// it only reads the operating system's "in use somewhere" flag for each one.
package detect

import "fmt"

// Kind is the type of device.
type Kind int

const (
	Mic Kind = iota
	Camera
)

func (k Kind) String() string {
	if k == Camera {
		return "camera"
	}
	return "mic"
}

// Source says how a state was learned. The spike compares Listener with Poll to
// find out whether the operating system's change notifications can be trusted.
type Source int

const (
	Initial  Source = iota // read when the device was first seen
	Listener               // the operating system said it changed
	Poll                   // read by the backstop poll
	Removed                // the device went away (unplugged, Bluetooth disconnected)
)

func (s Source) String() string {
	switch s {
	case Initial:
		return "initial"
	case Listener:
		return "listener"
	case Poll:
		return "poll"
	case Removed:
		return "removed"
	}
	return fmt.Sprintf("source(%d)", int(s))
}

// Event is one device's state.
type Event struct {
	Kind   Kind
	ID     uint32 // the operating system's ID for the device; stable while it stays connected
	Name   string
	InUse  bool
	Source Source
	// Err is set when the state could not be read; InUse is then false.
	Err bool
}

// Key identifies a device across events.
func (e Event) Key() string { return fmt.Sprintf("%s/%d", e.Kind, e.ID) }

// App is a process that has a microphone open (macOS 14.4 and later, and Windows).
type App struct {
	PID      int
	BundleID string
}
