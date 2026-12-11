package instance

import (
	"errors"

	"golang.org/x/sys/windows"
)

// Lock takes a per-session named mutex. It's held until the process exits.
// dir is unused on Windows.
func Lock(dir string) error {
	name, err := windows.UTF16PtrFromString(`Local\OnAirNotifier`)
	if err != nil {
		return err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return ErrRunning
	}
	if err != nil {
		return err
	}
	held = h
	return nil
}

var held windows.Handle
