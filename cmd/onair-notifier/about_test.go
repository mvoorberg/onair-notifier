package main

import (
	"strings"
	"testing"
)

func TestAboutTextRelease(t *testing.T) {
	b := build{Version: "1.2.0", Commit: "db48fc4", Date: "2026-12-10", Go: "1.24.0", Platform: "windows/amd64"}
	got := aboutText(b, "1.3.0", "https://on-air.example", true, `C:\cfg\config.json`, `C:\cache\notifier.log`)
	for _, want := range []string{
		"OnAir Notifier 1.2.0\n",
		"Commit db48fc4 of 2026-12-10\n",
		"Go 1.24.0, windows/amd64",
		"Version 1.3.0 is available",
		"Sign: https://on-air.example (connected)",
		`Settings: C:\cfg\config.json`,
		`Log: C:\cache\notifier.log`,
		"never records",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "uncommitted") {
		t.Errorf("clean build says uncommitted:\n%s", got)
	}
}

func TestAboutTextDev(t *testing.T) {
	b := build{Version: "dev", Commit: "db48fc4", Modified: true, Go: "1.24.0", Platform: "linux/amd64"}
	got := aboutText(b, "", "http://localhost:3000", false, "", "")
	for _, want := range []string{
		"development build",
		"Commit db48fc4, with uncommitted changes",
		"(not connected)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Settings:", "Log:"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("has %q with no path:\n%s", unwanted, got)
		}
	}
}

func TestBuildString(t *testing.T) {
	cases := map[string]build{
		"dev":                   {Version: "dev"},
		"1.2.0 (db48fc4)":       {Version: "1.2.0", Commit: "db48fc4"},
		"dev (db48fc4+changes)": {Version: "dev", Commit: "db48fc4", Modified: true},
	}
	for want, b := range cases {
		if got := b.String(); got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}
