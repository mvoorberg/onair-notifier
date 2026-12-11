//go:build linux || darwin

package instance

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Lock takes the per-user lock in dir. It's held until the process exits.
func Lock(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "notifier.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrRunning
		}
		return err
	}
	held = f // keep the file open, and so locked, for the life of the process
	return nil
}

var held *os.File
