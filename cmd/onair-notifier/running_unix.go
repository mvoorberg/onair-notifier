//go:build linux || darwin

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// otherCopies finds the other running copies by process name (the binary is
// onair-notifier in the .deb, the archive and the Mac app alike).
func otherCopies() []int {
	out, err := exec.Command("pgrep", "-x", "-U", strconv.Itoa(os.Getuid()), "onair-notifier").Output()
	if err != nil {
		return nil // none found (exit 1), or no pgrep
	}
	self := os.Getpid()
	var found []int
	for _, f := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(f); err == nil && pid != self {
			found = append(found, pid)
		}
	}
	return found
}

// stopCopy asks the copy to quit, and insists if it hasn't after 3 seconds.
func stopCopy(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := p.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	for i := 0; i < 30; i++ {
		if p.Signal(syscall.Signal(0)) != nil {
			return nil // gone
		}
		time.Sleep(100 * time.Millisecond)
	}
	return p.Kill()
}
