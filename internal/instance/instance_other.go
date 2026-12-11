//go:build !linux && !darwin && !windows

package instance

// Lock does nothing on this platform.
func Lock(dir string) error { return nil }
