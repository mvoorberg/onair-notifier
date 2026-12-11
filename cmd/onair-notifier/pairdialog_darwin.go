package main

import (
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// pairDialogDelay is none: the dialog's script brings it to the front itself.
const pairDialogDelay = 0

// pairDialog shows text with Hide and Cancel buttons, through AppleScript as
// About does. It gives up by itself once the code expires.
func pairDialog(title, text string, expires time.Duration, done <-chan struct{}) (cancelled bool, err error) {
	q := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	// activate: otherwise the dialog can open behind the browser showing the sign.
	script := "activate\n" +
		"display dialog " + q(text) + " with title " + q(title) +
		` buttons {"Cancel", "Hide"} default button "Hide" cancel button "Cancel" with icon note`
	if s := int(expires.Seconds()); s > 0 {
		script += fmt.Sprintf(" giving up after %d", s)
	}
	code, _, err := runDialog(exec.Command("osascript", "-e", script), done)
	if err != nil {
		return false, err
	}
	// The cancel button makes osascript fail with "User canceled. (-128)".
	return code != 0, nil
}
