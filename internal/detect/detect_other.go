//go:build (!darwin || !cgo) && !windows && !linux

package detect

import "errors"

// ErrUnsupported: Phase 0 detects on macOS (built with cgo), Windows and Linux only.
var ErrUnsupported = errors.New("detection works on macOS (built with cgo), Windows and Linux only in this spike")

// Start begins watching devices. Events arrive on the returned channel.
func Start() (<-chan Event, error) { return nil, ErrUnsupported }

// Recheck re-reads every device (the backstop poll), sending a Poll event for each.
func Recheck() {}

// MicApps lists the apps holding a microphone open, or nil where the OS can't say.
func MicApps() []App { return nil }

// MicAppsSupported reports whether MicApps can answer on this computer.
func MicAppsSupported() bool { return false }
