// Package instance makes sure only one OnAir Notifier runs per user, so
// starting it by hand while it already runs at login doesn't add a second icon.
package instance

import "errors"

// ErrRunning means another copy already holds the lock.
var ErrRunning = errors.New("OnAir Notifier is already running")
