package autostart

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// Windows uses the per-user Run key.

const (
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName = "OnAir Notifier"
)

// Supported reports whether start at login works here.
func Supported() bool { return true }

// Enabled reports whether the notifier starts at login.
func Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(valueName)
	return err == nil
}

// Enable starts exe (with args) at login.
func Enable(exe string, args ...string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	cmd := `"` + exe + `"`
	for _, a := range args {
		cmd += ` "` + a + `"`
	}
	return k.SetStringValue(valueName, cmd)
}

// Disable stops the notifier starting at login.
func Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
