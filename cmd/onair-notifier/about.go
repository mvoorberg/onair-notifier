package main

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"

	"github.com/mvoorberg/onair-notifier/internal/api"
	"github.com/mvoorberg/onair-notifier/internal/config"
)

// logFile is where setupLog writes, shown in About ("" if it couldn't open it).
var logFile string

// aboutOpen stops a second About dialog stacking on the first.
var aboutOpen atomic.Bool

// about shows the About dialog. It blocks until the dialog closes, so call it
// on its own goroutine.
func (a *app) about() {
	if !aboutOpen.CompareAndSwap(false, true) {
		return
	}
	defer aboutOpen.Store(false)
	a.mu.Lock()
	server, connected := a.cfg.ServerURL(), a.client.Token != ""
	latest := ""
	if a.latest != nil {
		latest = a.latest.Version
	}
	a.mu.Unlock()
	settings, _ := config.Path("")
	if err := showAbout("About OnAir Notifier", aboutText(buildInfo(), latest, server, connected, settings, logFile)); err != nil {
		warnf("about: %v", err)
	}
}

// build describes this binary: the release version, if one was stamped in
// with -ldflags "-X .../internal/api.Version=1.2.3", and the commit it was
// built from, which go build records by itself.
type build struct {
	Version  string // api.Version: "dev" unless stamped
	Commit   string // short hash, "" outside a git checkout
	Date     string // commit date, YYYY-MM-DD
	Modified bool   // built with uncommitted changes
	Go       string
	Platform string
}

func buildInfo() build {
	b := build{Version: api.Version, Go: strings.TrimPrefix(runtime.Version(), "go"), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return b
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			b.Commit = s.Value
			if len(b.Commit) > 7 {
				b.Commit = b.Commit[:7]
			}
		case "vcs.time":
			if len(s.Value) >= 10 {
				b.Date = s.Value[:10]
			}
		case "vcs.modified":
			b.Modified = s.Value == "true"
		}
	}
	return b
}

// String is the one-line version, also written to the log at startup.
func (b build) String() string {
	s := b.Version
	if b.Commit != "" {
		s += " (" + b.Commit
		if b.Modified {
			s += "+changes"
		}
		s += ")"
	}
	return s
}

// latest is a newer release found by the update check, or "".
func aboutText(b build, latest, server string, connected bool, settings, logPath string) string {
	var t strings.Builder
	if b.Version == "dev" {
		t.WriteString("OnAir Notifier, development build\n")
	} else {
		fmt.Fprintf(&t, "OnAir Notifier %s\n", b.Version)
	}
	if b.Commit != "" {
		fmt.Fprintf(&t, "Commit %s", b.Commit)
		if b.Date != "" {
			fmt.Fprintf(&t, " of %s", b.Date)
		}
		if b.Modified {
			t.WriteString(", with uncommitted changes")
		}
		t.WriteString("\n")
	}
	fmt.Fprintf(&t, "Go %s, %s\n", b.Go, b.Platform)
	if latest != "" {
		fmt.Fprintf(&t, "Version %s is available: choose Update available in the menu.\n", latest)
	}
	t.WriteString("\n")

	state := "not connected"
	if connected {
		state = "connected"
	}
	fmt.Fprintf(&t, "Sign: %s (%s)\n", server, state)
	if settings != "" {
		fmt.Fprintf(&t, "Settings: %s\n", settings)
	}
	if logPath != "" {
		fmt.Fprintf(&t, "Log: %s\n", logPath)
	}
	t.WriteString("\nLights your OnAir sign while this computer's microphone or camera is in use. " +
		"It only learns whether they're in use: it never records, listens or watches.")
	return t.String()
}
