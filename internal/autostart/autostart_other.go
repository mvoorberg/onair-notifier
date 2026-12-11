//go:build !linux && !windows

package autostart

// Supported reports whether start at login works here.
func Supported() bool { return false }

// Enabled reports whether the notifier starts at login.
func Enabled() bool { return false }

// Enable starts exe (with args) at login.
func Enable(exe string, args ...string) error { return ErrUnsupported }

// Disable stops the notifier starting at login.
func Disable() error { return ErrUnsupported }
