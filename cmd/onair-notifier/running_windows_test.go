package main

import "testing"

func TestIsNotifier(t *testing.T) {
	for name, want := range map[string]bool{
		"onair-notifier.exe":                                 true,
		"onair-notifier-0.1.4-windows-amd64.exe":             true,
		"onair-notifier-0.1.4-windows-amd64 (1).exe":         true,
		"onair-notifier-0.1.6-windows-setup.exe":             false, // the installer
		"onair-notifier-0.1.6-windows-setup.tmp":             false, // its second stage
		"onair-notifier-0.0.0-dev.9c9b664-windows-setup.exe": false,
		"notepad.exe": false,
	} {
		if got := isNotifier(name); got != want {
			t.Errorf("isNotifier(%q) = %v, want %v", name, got, want)
		}
	}
}
