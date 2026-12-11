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
	"github.com/mvoorberg/onair-notifier/internal/watch"
)

// Timings from the spike (SPIKE.md): 2 s filters device checks, 15 s rides
// out headset switches; the poll is a backstop the listeners haven't needed.
const (
	onDelay  = 2 * time.Second
	offDelay = 15 * time.Second
	poll     = 10 * time.Second
	pauseFor = time.Hour
)

func main() {
	server := flag.String("server", "", "the sign's address, for this run only (default: from settings, else "+config.DefaultServer+")")
	flag.Parse()

	dir, err := config.Dir()
	if err != nil {
		fatal(err)
	}
	setupLog()
	if err := instance.Lock(dir); err != nil {
		fatal(err)
	}

	cfg, err := config.Load("")
	if err != nil {
		log.Printf("settings unreadable, using defaults: %v", err)
	}
	if *server != "" {
		cfg.Server = strings.TrimRight(*server, "/")
	}
	a := newApp(cfg, *server == "", dir)
	a.firstRun()

	events, err := detect.Start()
	if err != nil {
		log.Printf("detect: %v", err)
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
	go func() { <-stop; systray.Quit() }()

	log.Printf("started: mode=%s server=%s connected=%v", a.watcher.Mode(), cfg.ServerURL(), a.client.Token != "")
	systray.Run(a.onReady, a.onExit)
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
		log.Printf("start at login: %v", err)
	}
	return err
}

// setupLog writes to notifier.log in the cache folder (~/.cache/onair-notifier
// on Linux) as well as stderr, keeping one older log.
func setupLog() {
	log.SetFlags(log.LstdFlags)
	base, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir := filepath.Join(base, "onair-notifier")
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	p := filepath.Join(dir, "notifier.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "onair-notifier:", err)
	os.Exit(1)
}
