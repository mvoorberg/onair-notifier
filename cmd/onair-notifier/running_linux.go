package main

import "os/exec"

func trayName() string { return "top bar (GNOME needs the AppIndicator extension)" }

// confirm asks a yes/no question with zenity or kdialog. Without either it
// can't ask, so it says no (and the caller explains what to do instead).
func confirm(title, text, yes, no string) bool {
	if p, err := exec.LookPath("zenity"); err == nil {
		return exec.Command(p, "--question", "--no-markup", "--title", title, "--text", text,
			"--ok-label", yes, "--cancel-label", no).Run() == nil
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return exec.Command(p, "--title", title, "--yesno", text, "--yes-label", yes, "--no-label", no).Run() == nil
	}
	message(title, "OnAir Notifier is already running. Choose Quit OnAir Notifier in its menu, then open this one again.")
	return false
}
