package main

import (
	"errors"
	"os/exec"
)

// showAbout uses whichever dialog tool the desktop has: zenity (GNOME and
// most others), kdialog (KDE), or, failing both, a notification.
func showAbout(title, text string) error {
	if p, err := exec.LookPath("zenity"); err == nil {
		return exec.Command(p, "--info", "--no-markup", "--title", title, "--text", text).Run()
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return exec.Command(p, "--title", title, "--msgbox", text).Run()
	}
	if p, err := exec.LookPath("notify-send"); err == nil {
		return exec.Command(p, title, text).Run()
	}
	return errors.New("no zenity, kdialog or notify-send to show it with")
}
