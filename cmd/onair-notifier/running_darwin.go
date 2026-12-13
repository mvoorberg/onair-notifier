package main

import (
	"os/exec"
	"strings"
)

func trayName() string { return "menu bar" }

// confirm asks a question with two buttons; the first is the default.
func confirm(title, text, yes, no string) bool {
	q := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	script := "display dialog " + q(text) + " with title " + q(title) +
		" buttons {" + q(no) + ", " + q(yes) + "} default button " + q(yes) + " with icon note"
	out, err := exec.Command("osascript", "-e", script).Output()
	return err == nil && strings.Contains(string(out), "button returned:"+yes)
}
