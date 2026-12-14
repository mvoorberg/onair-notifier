// OnAir Notifier lights your OnAir sign while you're on a call. It watches
// whether this computer's microphone or camera is in use (never what they
// hear or see) and tells the sign, from an icon in the tray or menu bar.
//
//	onair-notifier                  run in the tray
//	onair-notifier -server URL      use another sign (for development; not saved)
//
// "Connect to OnAir…" pairs it with your sign: you confirm a code on the sign,
// and from then on the icon follows the sign and its menu can switch it.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"fyne.io/systray"

	"github.com/mvoorberg/onair-notifier/internal/autostart"
	"github.com/mvoorberg/onair-notifier/internal/config"
	"github.com/mvoorberg/onair-notifier/internal/detect"
	"github.com/mvoorberg/onair-notifier/internal/instance"
	"github.com/mvoorberg/onair-notifier/internal/remotelog"
	"github.com/mvoorberg/onair-notifier/internal/watch"
)

// Timings from early testing: 2 s filters device checks. Going off waits 2 s
// too: 15 s (and then 10 s) felt slow ending a call, and
// a brief flicker during a headset switch is the better trade. The poll is a
// backstop the listeners haven't needed.
const (
	onDelay  = 2 * time.Second
	offDelay = 2 * time.Second
	poll     = 10 * time.Second
	pauseFor = time.Hour
)

func main() {
	server := flag.String("server", "", "the sign's address, for this run only (default: from settings, else "+config.DefaultServer+")")
	quit := flag.Bool("quit", false, "ask any running copy to quit, then exit (the Windows installer runs this before replacing it)")
	flag.Parse()
	if *quit {
		os.Exit(quitOthers())
	}

	dir, err := config.Dir()
	if err != nil {
		fatal(err)
	}
	cacheDir = setupLog()
	if err := instance.Lock(dir); errors.Is(err, instance.ErrRunning) {
		takeOver(dir) // returns once this copy holds the lock
	} else if err != nil {
		fatal(err)
	}
	startRemote(dir)
	checkLastRun(cacheDir)

	cfg, err := config.Load("")
	if err != nil {
		warnf("settings unreadable, using defaults: %v", err)
	}
	if *server != "" {
		cfg.Server = strings.TrimRight(*server, "/")
	}
	a := newApp(cfg, *server == "", dir)
	a.firstRun()

	events, err := detect.Start()
	if err != nil {
		if events == nil {
			errorf("detect: %v", err)
		} else {
			warnf("detect: %v", err)
		}
		a.detectErr = err
		a.detectDead = events == nil
	}
	a.watcher = watch.New(watch.Mode(cfg.Mode), onDelay, offDelay, func(bool) { a.update() }, a.update)
	if events != nil {
		go a.watcher.Run(events)
		go func() {
			for range time.Tick(poll) {
				detect.Recheck()
			}
		}()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-stop
		a.quitting("received " + sig.String())
		systray.Quit()
	}()

	a.started = time.Now()
	log.Printf("started: version=%s os=%s mode=%s server=%s connected=%v", buildInfo(), osVersion(), a.watcher.Mode(), cfg.ServerURL(), a.client.Token != "")
	settings, _ := json.Marshal(map[string]any{
		"mode":      string(a.watcher.Mode()),
		"server":    cfg.ServerURL(),
		"connected": a.client.Token != "",
	})
	remote.Send(remotelog.Info, "started", map[string]any{"event": "started", "object": string(settings)})
	systray.Run(a.onReady, a.onExit)
	a.onExit() // macOS returns from Run without calling it
}

// firstRun turns on start at login the first time, unless this is a
// throwaway build (go run) that won't exist at the next login.
func (a *app) firstRun() {
	if a.cfg.StartAtLogin != nil || !autostart.Supported() {
		if a.cfg.StartAtLogin != nil && *a.cfg.StartAtLogin && autostart.Enabled() {
			a.registerLogin() // refresh the path, in case the app moved
		}
		return
	}
	exe, err := os.Executable()
	if err != nil || strings.Contains(exe, "go-build") {
		log.Printf("not turning on start at login for a temporary build (%s)", exe)
		return
	}
	on := a.registerLogin() == nil
	a.cfg.StartAtLogin = &on
	a.save()
}

func (a *app) registerLogin() error {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err == nil {
		err = autostart.Enable(exe)
	}
	if err != nil {
		warnf("start at login: %v", err)
	}
	return err
}

// cacheDir holds the log, crash report and run marker ("" if unavailable).
var cacheDir string

// setupLog writes to notifier.log in the cache folder (~/.cache/onair-notifier
// on Linux) as well as stderr, keeping one older log. It returns the folder.
func setupLog() string {
	log.SetFlags(log.LstdFlags)
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(base, "onair-notifier")
	if os.MkdirAll(dir, 0o700) != nil {
		return ""
	}
	p := filepath.Join(dir, "notifier.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return dir
	}
	logFile = p
	// The file goes first: MultiWriter stops at the first failing writer, and a
	// windowsgui build has no valid stderr. (Crashes go to crash.log, sent to
	// LogMonster at the next start: see checkLastRun.)
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	return dir
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "onair-notifier:", err)
	os.Exit(1)
}
