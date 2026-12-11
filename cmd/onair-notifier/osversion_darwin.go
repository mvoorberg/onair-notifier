package main

import (
	"os/exec"
	"strings"
)

// osVersion is like "macOS 15.2 (24C101)".
func osVersion() string {
	v, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return "macOS"
	}
	s := "macOS " + strings.TrimSpace(string(v))
	if b, err := exec.Command("sw_vers", "-buildVersion").Output(); err == nil {
		s += " (" + strings.TrimSpace(string(b)) + ")"
	}
	return s
}
