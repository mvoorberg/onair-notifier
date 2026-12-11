// Package autostart starts OnAir Notifier when you log in.
package autostart

import "errors"

// ErrUnsupported means this platform has no start-at-login support yet.
// (The macOS app will register itself through its bundle instead.)
var ErrUnsupported = errors.New("start at login isn't supported here yet")
