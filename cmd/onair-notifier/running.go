package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/mvoorberg/onair-notifier/internal/api"
	"github.com/mvoorberg/onair-notifier/internal/instance"
)

const runningTitle = "OnAir Notifier"

// takeOver runs when another copy already holds the lock, typically an older
// version still running after a new one was downloaded. It offers to quit
// that copy and start this one; otherwise it says where the running one is.
// It returns once this copy holds the lock, or exits.
func takeOver(dir string) {
	others := otherCopies()
	where := "Look for its icon in the " + trayName() + "."
	if len(others) == 0 {
		// Holding the lock, but not found by name (renamed, or another user's session).
		message(runningTitle, "OnAir Notifier is already running. "+where)
		os.Exit(0)
	}
	this := "this copy"
	if api.Version != "dev" {
		this = "this copy (version " + api.Version + ")"
	}
	text := fmt.Sprintf("OnAir Notifier is already running. %s\n\nQuit it and run %s instead?", where, this)
	if !confirm(runningTitle, text, "Run this copy", "Keep the running one") {
		os.Exit(0)
	}
	for _, pid := range others {
		if err := stopCopy(pid); err != nil {
			log.Printf("stopping the running copy (pid %d): %v", pid, err)
		}
	}
	// It was stopped on purpose: don't report it as a crash at the next start.
	os.Remove(filepath.Join(cacheDir, "running"))

	deadline := time.Now().Add(5 * time.Second)
	for {
		err := instance.Lock(dir)
		if err == nil {
			log.Printf("replaced the running copy (pid %v)", others)
			return
		}
		if !errors.Is(err, instance.ErrRunning) || time.Now().After(deadline) {
			message(runningTitle, "The running copy of OnAir Notifier didn't quit. Choose Quit OnAir Notifier in its menu, then open this one again.")
			os.Exit(1)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// quitOthers asks every running copy to quit, insisting on any that don't,
// and returns the exit status: 0 once none is left. The copies log why they
// quit; this one writes nothing and shows nothing.
func quitOthers() int {
	code := 0
	for _, pid := range otherCopies() {
		if err := stopCopy(pid); err != nil {
			fmt.Fprintf(os.Stderr, "stopping pid %d: %v\n", pid, err)
			code = 1
		}
	}
	return code
}

// message shows a dialog with just OK.
func message(title, text string) {
	if err := showAbout(title, text); err != nil {
		log.Printf("%s (couldn't show it: %v)", text, err)
	}
}
