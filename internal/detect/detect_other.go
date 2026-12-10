//go:build !darwin || !cgo

package detect

import "errors"

// ErrUnsupported: Phase 0 detects on macOS only (built with cgo).
var ErrUnsupported = errors.New("detection is macOS-only in this spike (and needs cgo)")

// Start begins watching devices. Events arrive on the returned channel.
func Start() (<-chan Event, error) { return nil, ErrUnsupported }

// Recheck re-reads every device (the backstop poll), sending a Poll event for each.
func Recheck() {}

// MicApps lists the apps holding a microphone open, or nil where the OS can't say.
func MicApps() []App { return nil }

// MicAppsSupported reports whether MicApps can answer on this computer.
func MicAppsSupported() bool { return false }
