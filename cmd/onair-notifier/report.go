package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/mvoorberg/onair-notifier/internal/deviceid"
	"github.com/mvoorberg/onair-notifier/internal/remotelog"
)

// remote sends start-ups, problems and crashes to LogMonster. Nil (sending
// nothing) when the build has no key.
var remote *remotelog.Logger

// startRemote starts remote logging. dir is the config folder, which keeps
// this install's device ID.
func startRemote(dir string) {
	if remotelog.Key == "" {
		log.Printf("remote logging off: no key in this build")
		return
	}
	host, _ := os.Hostname()
	id, err := deviceid.Get(dir)
	if err != nil {
		log.Printf("device ID: %v", err) // still sent if made, just not kept
	}
	// LogMonster stores only its own attributes (remotelog.Attributes): the
	// device ID goes in instance, and the build and the OS together in agent.
	remote = remotelog.New(remotelog.URL(remotelog.Key), map[string]any{
		"app":      "onair-notifier",
		"agent":    agent(buildInfo(), osVersion()),
		"host":     host,
		"instance": id,
		"pid":      strconv.Itoa(os.Getpid()),
	})
}

// agent describes this build and where it runs, in one string such as
// "onair-notifier dev (2f71f49+changes); macOS 27.2.1 (26B131); darwin/arm64; go1.24.0".
func agent(b build, osv string) string {
	return fmt.Sprintf("onair-notifier %s; %s; %s/%s; go%s", b, osv, runtime.GOOS, runtime.GOARCH, b.Go)
}

// warnf and errorf log locally and to LogMonster.
func warnf(format string, args ...any)  { report(remotelog.Warn, format, args...) }
func errorf(format string, args ...any) { report(remotelog.Error, format, args...) }

func report(level int, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Print(msg)
	remote.Send(level, msg, nil)
}

// ---- Crashes ----
//
// A crashed process can't report itself, so each run checks how the last one
// ended. Two files in the cache folder say:
//
//	crash.log  Go writes a fatal error here (debug.SetCrashOutput).
//	running    made at start, removed on a clean quit. Still there with no
//	           crash.log means the process died outside Go's reach: killed,
//	           or a crash in Windows code (as the COM vtable bug did).

const crashTail = 8 << 10 // the end of a crash report is enough to send

// checkLastRun reports how the previous run ended, then sets up this run's
// crash file and marker. dir is the cache folder; "" skips it all.
func checkLastRun(dir string) {
	if dir == "" {
		return
	}
	crashPath := filepath.Join(dir, "crash.log")
	markerPath := filepath.Join(dir, "running")

	marker, markerErr := os.ReadFile(markerPath)
	crash := readTail(crashPath, crashTail)
	switch {
	case crash != "":
		log.Printf("the last run crashed:\n%s", crash)
		remote.Send(remotelog.Fatal, "the last run crashed ("+strings.TrimSpace(string(marker))+")",
			map[string]any{"event": "crash", "stack": crash})
		os.Rename(crashPath, crashPath+".old")
	case markerErr == nil:
		msg := "the last run ended unexpectedly, without a crash report (" + strings.TrimSpace(string(marker)) + ")"
		log.Print(msg)
		remote.Send(remotelog.Error, msg, map[string]any{"event": "unclean exit"})
	}

	f, err := os.OpenFile(crashPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err == nil {
		err = debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close() // SetCrashOutput keeps its own copy
	}
	if err != nil {
		warnf("crash output: %v", err)
	}
	b := buildInfo()
	note := "pid " + strconv.Itoa(os.Getpid()) + ", version " + b.String() + ", started " + time.Now().Format(time.RFC3339)
	if err := os.WriteFile(markerPath, []byte(note), 0o600); err != nil {
		log.Printf("run marker: %v", err)
	}
}

// cleanExit removes the marker, so the next run knows this one quit properly.
func cleanExit(dir string) {
	if dir != "" {
		os.Remove(filepath.Join(dir, "running"))
	}
}

// readTail is the last n bytes of a file, "" if it's missing or empty.
func readTail(path string, n int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() == 0 {
		return ""
	}
	if fi.Size() > n {
		f.Seek(-n, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	return strings.TrimSpace(string(b))
}
