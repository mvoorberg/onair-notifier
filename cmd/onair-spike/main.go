// onair-spike is the Phase 0 experiment for OnAir Notifier: it prints every
// microphone and camera "in use" change on this computer (macOS or Windows), and what the notifier
// would tell the sign after debouncing. It sends nothing anywhere.
//
//	go run ./cmd/onair-spike                  # mic or camera, 2s on, 15s off
//	go run ./cmd/onair-spike -mode camera     # camera only
//	go run ./cmd/onair-spike -poll 0          # listeners only, no backstop poll
//
// Each line says whether a change came from the operating system's listener
// or from the backstop poll. A "MISSED" line means the poll found a change the
// listener never reported: the thing Phase 0 is checking for.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mvoorberg/onair-notifier/internal/debounce"
	"github.com/mvoorberg/onair-notifier/internal/detect"
)

type device struct {
	kind  detect.Kind
	name  string
	inUse bool
}

type stats struct {
	listener, poll, missed, onAir int
	onAirSince                    time.Time
	onAirTotal                    time.Duration
}

func main() {
	mode := flag.String("mode", "mic-or-camera", "what counts as a call: mic-or-camera or camera")
	on := flag.Duration("on", 2*time.Second, "how long a device must stay in use before ON AIR")
	off := flag.Duration("off", 15*time.Second, "how long everything must stay idle before off")
	poll := flag.Duration("poll", 2*time.Second, "backstop poll interval (0 turns it off)")
	apps := flag.Bool("apps", true, "show which apps hold the mic (macOS 14.4+, Windows)")
	flag.Parse()
	if *mode != "mic-or-camera" && *mode != "camera" {
		fmt.Fprintln(os.Stderr, "-mode must be mic-or-camera or camera")
		os.Exit(2)
	}

	events, err := detect.Start()
	if events == nil {
		fmt.Fprintln(os.Stderr, "onair-spike:", err)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning:", err, "(device add/remove may be missed; the poll still catches it)")
	}

	var (
		mu      sync.Mutex
		devices = map[string]*device{}
		st      stats
	)
	started := time.Now()
	logf("watching: mode=%s on=%s off=%s poll=%s mic-apps=%v", *mode, *on, *off, *poll, detect.MicAppsSupported())

	d := &debounce.Debouncer{On: *on, Off: *off}
	d.OnChange = func(v bool) {
		mu.Lock()
		if v {
			st.onAir++
			st.onAirSince = time.Now()
		} else if !st.onAirSince.IsZero() {
			st.onAirTotal += time.Since(st.onAirSince)
			st.onAirSince = time.Time{}
		}
		mu.Unlock()
		if v {
			logf(">>> ON AIR   (the notifier would tell the sign: in a call)")
		} else {
			logf("<<< off      (the notifier would tell the sign: call over)")
		}
	}

	// Whether anything counts as a call right now, under the chosen mode.
	raw := func() bool {
		for _, dev := range devices {
			if dev.inUse && (dev.kind == detect.Camera || *mode == "mic-or-camera") {
				return true
			}
		}
		return false
	}

	if *poll > 0 {
		go func() {
			for range time.Tick(*poll) {
				detect.Recheck()
			}
		}()
	}

	go func() {
		for e := range events {
			mu.Lock()
			key := e.Key()
			prev, known := devices[key]
			switch {
			case e.Source == detect.Removed:
				if known {
					logf("%-6s %-34s removed", e.Kind, quote(prev.name))
					delete(devices, key)
				}
			case e.Source == detect.Poll:
				if known && prev.inUse != e.InUse {
					st.missed++
					prev.inUse = e.InUse
					logf("%-6s %-34s %-7s [MISSED by the listener, found by the poll]", e.Kind, quote(e.Name), state(e))
				}
			default:
				if e.Source == detect.Listener {
					st.listener++
				}
				changed := !known || prev.inUse != e.InUse
				if !known {
					prev = &device{kind: e.Kind, name: e.Name}
					devices[key] = prev
				}
				prev.inUse = e.InUse
				if changed || e.Err {
					line := fmt.Sprintf("%-6s %-34s %-7s [%s]", e.Kind, quote(e.Name), state(e), e.Source)
					if e.Kind == detect.Mic && e.InUse && *apps {
						line += "  apps: " + micApps()
					}
					logf("%s", line)
				}
			}
			if e.Source == detect.Poll {
				st.poll++
			}
			r := raw()
			mu.Unlock()
			d.Set(r)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	fmt.Println()

	mu.Lock()
	defer mu.Unlock()
	if !st.onAirSince.IsZero() {
		st.onAirTotal += time.Since(st.onAirSince)
	}
	logf("summary after %s: %d listener events, %d MISSED (found only by the poll), went ON AIR %d times for %s in total",
		time.Since(started).Round(time.Second), st.listener, st.missed, st.onAir, st.onAirTotal.Round(time.Second))
	names := make([]string, 0, len(devices))
	for _, dev := range devices {
		names = append(names, fmt.Sprintf("%s %s", dev.kind, quote(dev.name)))
	}
	sort.Strings(names)
	logf("devices seen at exit: %s", strings.Join(names, ", "))
}

func state(e detect.Event) string {
	switch {
	case e.Err:
		return "UNREADABLE"
	case e.InUse:
		return "IN USE"
	}
	return "idle"
}

func micApps() string {
	if !detect.MicAppsSupported() {
		return "(needs macOS 14.4+)"
	}
	list := detect.MicApps()
	if len(list) == 0 {
		return "(none reported)"
	}
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = a.BundleID
		if a.PID != 0 {
			parts[i] += fmt.Sprintf(" (pid %d)", a.PID)
		}
	}
	return strings.Join(parts, ", ")
}

func quote(s string) string { return `"` + s + `"` }

func logf(format string, args ...any) {
	fmt.Printf("%s  %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}
