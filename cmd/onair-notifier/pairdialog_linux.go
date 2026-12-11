package main

import (
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// pairDialogDelay lets the browser open the sign first: nothing brings the
// dialog forward afterwards, so it could open behind the browser.
const pairDialogDelay = time.Second

// pairDialog uses whichever dialog tool the desktop has, as About does:
// zenity, then kdialog, then (with no buttons) a notification.
func pairDialog(title, text string, expires time.Duration, done <-chan struct{}) (cancelled bool, err error) {
	if p, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--question", "--no-markup", "--title", title, "--text", text,
			"--ok-label", "Hide", "--cancel-label", "Cancel"}
		if s := int(expires.Seconds()); s > 0 {
			args = append(args, "--timeout", fmt.Sprint(s))
		}
		// 0 is Hide, 1 is Cancel (or the window closed), 5 the timeout.
		code, _, err := runDialog(exec.Command(p, args...), done)
		return code == 1, err
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		code, _, err := runDialog(exec.Command(p, "--title", title, "--yesno", text,
			"--yes-label", "Hide", "--no-label", "Cancel"), done)
		return code == 1, err
	}
	if p, err := exec.LookPath("notify-send"); err == nil {
		return false, exec.Command(p, title, text).Run()
	}
	return false, errors.New("no zenity, kdialog or notify-send to show it with")
}
