package main

import (
	"os/exec"
	"strings"
)

func showAbout(title, text string) error {
	q := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	script := "display dialog " + q(text) + " with title " + q(title) +
		` buttons {"OK"} default button "OK" with icon note`
	return exec.Command("osascript", "-e", script).Run()
}
