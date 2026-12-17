package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"

	"github.com/mvoorberg/onair-notifier/internal/api"
	"github.com/mvoorberg/onair-notifier/internal/autostart"
	"github.com/mvoorberg/onair-notifier/internal/config"
	"github.com/mvoorberg/onair-notifier/internal/icon"
	"github.com/mvoorberg/onair-notifier/internal/remotelog"
	"github.com/mvoorberg/onair-notifier/internal/token"
	"github.com/mvoorberg/onair-notifier/internal/update"
	"github.com/mvoorberg/onair-notifier/internal/watch"
)

// The notifier tells the sign at once when a call starts or ends. Otherwise it
// checks in to say it's alive, and to keep its icon in step with changes made
// elsewhere: every syncBusy while the sign is lit, a meeting is near or this
// computer is on a call, else every syncIdle. syncIdle must stay well inside
// the server's HELPER_STALE_SECONDS (180 s), or a call would be dropped.
const (
	syncBusy = 5 * time.Second
	syncIdle = 30 * time.Second
	// syncGap is the least time between check-ins, however often something asks
	// for one, so no burst of events or call changes can flood the server.
	syncGap = time.Second
)

// While the server's event stream is open it says at once when the sign is
// switched, skipped or lit by a call, so the notifier checks in every syncIdle
// (and when a meeting starts or ends) instead of every syncBusy. A dropped
// stream is reopened after streamRetryMin, doubling up to streamRetryMax; a
// server without one is asked again after streamNoServer.
const (
	streamRetryMin = 5 * time.Second
	streamRetryMax = 5 * time.Minute
	streamNoServer = 30 * time.Minute
)

type app struct {
	mu         sync.Mutex
	cfg        config.Config
	saveServer bool // false when -server overrides the saved address
	watcher    *watch.Watcher
	detectErr  error // a warning from detect.Start, or why it failed
	detectDead bool  // nothing can be watched at all
	pauseTimer *time.Timer
	ready      bool
	exitOnce   sync.Once // onExit's work runs once, however the app quits

	tokens  token.Store
	client  *api.Client // Token is "" until paired
	sign    *api.Sign   // what the sign showed at the last sync; nil until the first
	syncErr error       // why the last sync failed, if it did
	outage  outage      // the current run of failed syncs, for the log
	pairing *api.Pairing
	// lastLook is when checkWake last read the clock, to notice sleep.
	lastLook time.Time
	// While pairing: pairDone closes when it ends, and pairStop cancels it.
	pairDone <-chan struct{}
	pairStop func()
	inCall   bool // what this computer reports: on a call and not paused
	// The last call was hung up: it ended with no mic or camera in use, rather
	// than by a pause or a switch to camera only. Lets the sign end its meeting.
	callEnded bool
	streaming bool            // the server's event stream is open for this client
	wake      chan struct{}   // asks the sync loop to sync now
	latest    *update.Release // a newer version to offer, once found

	status, devices, signLine, toggle, pause, micOrCam, camOnly, login, connect, open, updateItem, aboutItem, quit *systray.MenuItem
}

func newApp(cfg config.Config, saveServer bool, dir string) *app {
	a := &app{cfg: cfg, saveServer: saveServer, tokens: token.Store{Dir: dir}, wake: make(chan struct{}, 1)}
	tok, err := a.tokens.Get(cfg.ServerURL())
	if err != nil {
		warnf("reading the token: %v", err)
	}
	a.client = api.New(cfg.ServerURL(), tok)
	return a
}

func (a *app) onReady() {
	a.signLine = systray.AddMenuItem("Sign: not connected", "")
	a.signLine.Disable()
	a.toggle = systray.AddMenuItem("Go ON AIR", "Switch the sign, like its own button")
	a.toggle.Hide()
	systray.AddSeparator()

	a.status = systray.AddMenuItem("Starting…", "")
	a.status.Disable()
	a.devices = systray.AddMenuItem("", "")
	a.devices.Disable()
	a.devices.Hide()
	a.pause = systray.AddMenuItem("Pause for 1 hour", "Don't report calls for an hour")
	systray.AddSeparator()
	a.micOrCam = systray.AddMenuItemCheckbox("Detect microphone or camera", "Any call, including audio-only", false)
	a.camOnly = systray.AddMenuItemCheckbox("Detect camera only", "Only video calls; ignores dictation and voice notes", false)
	systray.AddSeparator()
	a.login = systray.AddMenuItemCheckbox("Start at login", "", autostart.Enabled())
	if !autostart.Supported() {
		a.login.Disable()
	}
	systray.AddSeparator()

	a.connect = systray.AddMenuItem("Connect to OnAir…", "Pair this computer with your sign")
	a.open = systray.AddMenuItem("Open OnAir", "Open the sign in your browser")
	systray.AddSeparator()
	a.updateItem = systray.AddMenuItem("Update available…", "Download the newer version")
	a.updateItem.Hide()
	a.aboutItem = systray.AddMenuItem("About OnAir Notifier…", "Version and where its files are")
	a.quit = systray.AddMenuItem("Quit OnAir Notifier", "")

	a.mu.Lock()
	a.ready = true
	if a.cfg.Paused(time.Now()) {
		a.schedulePauseEnd()
	}
	a.mu.Unlock()
	a.update()
	go a.handleClicks()
	go a.syncLoop()
	go a.streamLoop()
	go a.updateLoop()
	go a.wakeLoop()
}

func (a *app) handleClicks() {
	for {
		select {
		case <-a.toggle.ClickedCh:
			a.mu.Lock()
			on := a.sign == nil || !a.sign.Live()
			a.mu.Unlock()
			a.menuClick(map[bool]string{true: "turn sign on", false: "turn sign off"}[on])
			go a.flip()
		case <-a.pause.ClickedCh:
			a.mu.Lock()
			paused := a.cfg.Paused(time.Now())
			a.mu.Unlock()
			a.menuClick(map[bool]string{true: "resume", false: "pause"}[paused])
			a.togglePause()
		case <-a.micOrCam.ClickedCh:
			a.menuClick("detect mic or camera")
			a.setMode(watch.MicOrCamera)
		case <-a.camOnly.ClickedCh:
			a.menuClick("detect camera only")
			a.setMode(watch.CameraOnly)
		case <-a.login.ClickedCh:
			a.menuClick(map[bool]string{true: "start at login off", false: "start at login on"}[autostart.Enabled()])
			a.toggleLogin()
		case <-a.connect.ClickedCh:
			a.mu.Lock()
			item := "connect"
			switch {
			case a.pairing != nil:
				item = "show pairing code"
			case a.client.Token != "":
				item = "disconnect"
			}
			a.mu.Unlock()
			a.menuClick(item)
			go a.connectOrDisconnect()
		case <-a.open.ClickedCh:
			a.menuClick("open onair")
			a.openURL(a.serverURL())
		case <-a.updateItem.ClickedCh:
			a.menuClick("update")
			a.mu.Lock()
			r := a.latest
			a.mu.Unlock()
			if r != nil {
				a.openURL(r.URL)
			}
		case <-a.aboutItem.ClickedCh:
			a.menuClick("about")
			go a.about()
		case <-a.quit.ClickedCh:
			a.menuClick("quit") // onExit sends it
			systray.Quit()
			return
		}
	}
}

// menuClick records a menu choice, here and in LogMonster. item names what
// the click did, which for some items depends on the state when clicked.
func (a *app) menuClick(item string) {
	log.Printf("menu: %s", item)
	remote.Send(remotelog.Info, "menu: "+item, map[string]any{"event": "menu click"})
}

// onExit tells the sign, notes the clean quit and sends what's queued. systray
// calls it on Linux and Windows; on macOS it doesn't (its Quit stops the event
// loop rather than terminating the app), so main calls it too once Run returns.
func (a *app) onExit() { a.exitOnce.Do(a.exit) }

func (a *app) exit() {
	a.mu.Lock()
	c, inCall := a.client, a.inCall
	a.mu.Unlock()
	if c.Token != "" && inCall {
		// Let the sign go straight away rather than after the heartbeat runs out.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		// Quitting isn't hanging up: the meeting stays on the sign.
		if _, err := c.State(ctx, false, false); err != nil {
			warnf("telling the sign at quit: %v", err)
		}
		cancel()
	}
	log.Printf("quit")
	cleanExit(cacheDir)
	remote.Flush(3 * time.Second)
}

// ---- Talking to the sign ----

// syncLoop reports this computer's call state every few seconds (and at once
// when it changes) and keeps the icon in step with the sign.
func (a *app) syncLoop() {
	for {
		started := time.Now()
		a.syncOnce()
		wait := time.NewTimer(a.syncInterval())
		select {
		case <-wait.C:
		case <-a.wake:
			wait.Stop()
			time.Sleep(syncGap - time.Since(started)) // no-op once syncGap has passed
		}
	}
}

// syncInterval is how long to wait before the next check-in.
func (a *app) syncInterval() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.streaming {
		// Changes made elsewhere arrive as events; only the clock is left to
		// watch: a meeting starting or ending.
		wait := syncIdle
		if a.sign != nil {
			for _, at := range []*time.Time{a.sign.StartsAt, a.sign.EndsAt} {
				if at == nil {
					continue
				}
				if d := time.Until(*at) + time.Second; d > 0 && d < wait {
					wait = d
				}
			}
		}
		return max(wait, syncGap)
	}
	if a.inCall || (a.sign != nil && a.sign.Status != "idle") {
		return syncBusy
	}
	return syncIdle
}

// streamLoop keeps the server's event stream open while this computer is
// connected, and checks in whenever it says something changed.
func (a *app) streamLoop() {
	retry := streamRetryMin
	for {
		a.mu.Lock()
		c := a.client
		a.mu.Unlock()
		if c.Token == "" {
			time.Sleep(streamRetryMin)
			continue
		}

		ctx, cancel := context.WithCancel(context.Background())
		go a.cancelOnNewClient(ctx, c, cancel)
		opened := time.Time{}
		err := c.Events(ctx, func() {
			opened = time.Now()
			a.setStreaming(c, true)
			a.syncNow() // anything may have changed while it was closed
		}, a.syncNow)
		cancel()
		if a.setStreaming(c, false) {
			log.Printf("event stream closed: %v", err)
		}

		var wait time.Duration
		switch {
		case errors.Is(err, api.ErrNoEvents):
			wait = streamNoServer
		case !opened.IsZero() && time.Since(opened) > time.Minute:
			retry = streamRetryMin // it was working: a blip, come straight back
			wait = retry
		default:
			wait = retry
			retry = min(retry*2, streamRetryMax)
		}
		time.Sleep(wait)
	}
}

// cancelOnNewClient ends c's stream once this computer is disconnected or re-paired.
func (a *app) cancelOnNewClient(ctx context.Context, c *api.Client, cancel func()) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			a.mu.Lock()
			changed := a.client != c
			a.mu.Unlock()
			if changed {
				cancel()
				return
			}
		}
	}
}

// setStreaming records whether c's stream is open, and reports whether that changed.
func (a *app) setStreaming(c *api.Client, on bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != c || a.streaming == on {
		return false
	}
	a.streaming = on
	if on {
		log.Printf("event stream open")
	}
	return true
}

func (a *app) syncOnce() {
	a.checkWake() // so a wake is logged before any failure it causes
	a.mu.Lock()
	c, inCall, ended := a.client, a.inCall, a.callEnded
	a.mu.Unlock()
	if c.Token == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sign, err := c.State(ctx, inCall, ended)
	a.gotSign(c, sign, err)
}

// gotSign records an answer from the sign (or why there wasn't one).
func (a *app) gotSign(c *api.Client, sign api.Sign, err error) {
	a.mu.Lock()
	if c != a.client { // disconnected or re-paired meanwhile
		a.mu.Unlock()
		return
	}
	switch {
	case errors.Is(err, api.ErrDisconnected):
		warnf("the sign says this computer is no longer connected")
		a.forget()
	case err != nil:
		begins, warn := a.outage.fail(time.Now())
		switch {
		case begins:
			report(remotelog.Info, "can't reach the sign: %v", err)
		case warn:
			warnf("can't reach the sign for %s: %v", a.outage.lasted(time.Now()).Round(time.Second), err)
		}
		a.syncErr = err
	default:
		if d := a.outage.end(time.Now()); d > 0 {
			report(remotelog.Info, "reached the sign again after %s", d.Round(time.Second))
		} else if a.syncErr != nil {
			report(remotelog.Info, "reached the sign again")
		}
		if a.sign == nil || a.sign.Status != sign.Status || a.sign.Reason != sign.Reason {
			log.Printf("sign: %s", describeSign(sign))
		}
		a.syncErr = nil
		a.sign = &sign
	}
	a.mu.Unlock()
	a.update()
}

// flip is the menu's Go ON AIR / Turn off.
func (a *app) flip() {
	a.mu.Lock()
	c := a.client
	on := a.sign == nil || !a.sign.Live()
	a.mu.Unlock()
	if c.Token == "" {
		return
	}
	log.Printf("switching the sign %s", map[bool]string{true: "on", false: "off"}[on])
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sign, err := c.Switch(ctx, on)
	a.gotSign(c, sign, err)
}

// connectOrDisconnect is the menu's Connect… / Disconnect / pairing code item.
func (a *app) connectOrDisconnect() {
	a.mu.Lock()
	c, pairing := a.client, a.pairing
	a.mu.Unlock()
	switch {
	case pairing != nil:
		// Bring back the page and the code, in case either was closed.
		a.openURL(pairing.URL)
		a.mu.Lock()
		done, stop := a.pairDone, a.pairStop
		a.mu.Unlock()
		go showPairCode(*pairing, done, stop)
	case c.Token != "":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := c.Disconnect(ctx); err != nil && !errors.Is(err, api.ErrDisconnected) {
			warnf("disconnecting on the server: %v (forgetting it here anyway)", err)
		}
		cancel()
		a.mu.Lock()
		a.forget()
		a.mu.Unlock()
		log.Printf("disconnected")
		a.update()
	default:
		a.pair()
	}
}

// pair asks for a code, opens the sign to confirm it, and waits for the token.
func (a *app) pair() {
	name, _ := os.Hostname()
	if name == "" {
		name = "Computer"
	}
	a.mu.Lock()
	base := a.cfg.ServerURL()
	a.mu.Unlock()
	c := api.New(base, "")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	p, err := c.StartPairing(ctx, name)
	cancel()
	if err != nil {
		warnf("connecting: %v", err)
		a.mu.Lock()
		a.syncErr = fmt.Errorf("couldn't start connecting: %w", err)
		a.mu.Unlock()
		a.update()
		return
	}
	log.Printf("pairing: code %s, waiting for it to be confirmed on the sign", p.Code)
	done := make(chan struct{})
	defer close(done) // takes the code window away, however pairing ends
	stopped := make(chan struct{})
	stop := sync.OnceFunc(func() { close(stopped) })
	a.mu.Lock()
	a.pairing = &p
	a.pairDone, a.pairStop = done, stop
	a.syncErr = nil
	a.mu.Unlock()
	a.update()
	a.openURL(p.URL)
	go func() {
		// Where needed, give the browser a moment to come forward first, so the
		// code opens on top of it (see pairDialogDelay).
		select {
		case <-time.After(pairDialogDelay):
			showPairCode(p, done, stop)
		case <-done:
		}
	}()

	deadline := time.Now().Add(time.Duration(p.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-time.After(3 * time.Second):
		case <-stopped:
			log.Printf("pairing: cancelled")
			a.endPairing()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		tok, err := c.CheckPairing(ctx, p.ID)
		cancel()
		if errors.Is(err, api.ErrExpired) {
			break
		}
		if err != nil || tok == "" {
			continue // still waiting, or a network blip
		}
		if err := a.tokens.Set(base, tok); err != nil {
			errorf("saving the token: %v (connected until quit)", err)
		}
		a.mu.Lock()
		a.pairing, a.pairDone, a.pairStop = nil, nil, nil
		a.client = api.New(base, tok)
		a.sign, a.syncErr, a.streaming = nil, nil, false
		a.outage = outage{}
		a.mu.Unlock()
		log.Printf("connected")
		a.syncNow()
		a.update()
		return
	}
	log.Printf("pairing: the code expired or was cancelled on the sign")
	a.endPairing()
}

// endPairing forgets the pairing under way and updates the menu.
func (a *app) endPairing() {
	a.mu.Lock()
	a.pairing, a.pairDone, a.pairStop = nil, nil, nil
	a.mu.Unlock()
	a.update()
}

// forget drops the token. Called with mu held.
func (a *app) forget() {
	if err := a.tokens.Delete(a.client.Base); err != nil {
		warnf("forgetting the token: %v", err)
	}
	a.client = api.New(a.client.Base, "")
	a.sign, a.syncErr, a.streaming = nil, nil, false
	a.outage = outage{}
}

func (a *app) syncNow() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *app) serverURL() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.ServerURL()
}

func (a *app) openURL(url string) {
	if err := openURL(url); err != nil {
		log.Printf("open %s: %v", url, err)
	}
}

// ---- Local settings ----

func (a *app) togglePause() {
	a.mu.Lock()
	if a.cfg.Paused(time.Now()) {
		a.cfg.PausedUntil = time.Time{}
		if a.pauseTimer != nil {
			a.pauseTimer.Stop()
		}
		log.Printf("resumed")
	} else {
		a.cfg.PausedUntil = time.Now().Add(pauseFor).Truncate(time.Second)
		a.schedulePauseEnd()
		log.Printf("paused until %s", a.cfg.PausedUntil.Format("15:04"))
	}
	a.save()
	a.mu.Unlock()
	a.update()
}

// schedulePauseEnd is called with mu held.
func (a *app) schedulePauseEnd() {
	if a.pauseTimer != nil {
		a.pauseTimer.Stop()
	}
	a.pauseTimer = time.AfterFunc(time.Until(a.cfg.PausedUntil), func() {
		log.Printf("pause over")
		a.update()
	})
}

func (a *app) setMode(m watch.Mode) {
	a.mu.Lock()
	a.cfg.Mode = string(m)
	a.save()
	a.mu.Unlock()
	log.Printf("mode: %s", m)
	a.watcher.SetMode(m) // calls update
}

func (a *app) toggleLogin() {
	var err error
	on := !autostart.Enabled()
	if on {
		err = a.registerLogin()
	} else if err = autostart.Disable(); err != nil {
		warnf("start at login: %v", err)
	}
	if err == nil {
		a.mu.Lock()
		a.cfg.StartAtLogin = &on
		a.save()
		a.mu.Unlock()
		log.Printf("start at login: %v", on)
	}
	a.update()
}

// save is called with mu held.
func (a *app) save() {
	c := a.cfg
	if !a.saveServer {
		if saved, err := config.Load(""); err == nil {
			c.Server = saved.Server
		}
	}
	if err := config.Save("", c); err != nil {
		warnf("saving settings: %v", err)
	}
}

// ---- The icon and menu ----

// update works out the call state, tells the sync loop about a change, and
// redraws the icon and menu. Safe from any goroutine, as often as you like.
func (a *app) update() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watcher == nil {
		return
	}
	paused := a.cfg.Paused(time.Now())
	onCall := a.watcher.OnCall()
	if report := onCall && !paused; report != a.inCall {
		a.inCall = report
		a.callEnded = !report && !onCall && !a.watcher.AnyInUse()
		switch {
		case report:
			log.Printf(">>> on a call")
		case a.callEnded:
			log.Printf("<<< not on a call (hung up)")
		default:
			log.Printf("<<< not on a call")
		}
		a.syncNow()
	}
	if !a.ready {
		return
	}
	connected := a.client.Token != ""

	// The icon follows the sign. Not connected, it shows this computer's own call.
	look := icon.Off
	switch {
	case connected && a.sign != nil && a.sign.Status == "live":
		look = icon.Live
	case connected && a.sign != nil && a.sign.Status == "soon":
		look = icon.Soon
	case !connected && a.inCall:
		look = icon.Live
	}
	badge := icon.NoBadge
	switch {
	case a.detectDead || (connected && a.syncErr != nil):
		badge = icon.Problem
	case paused:
		badge = icon.Paused
	}
	systray.SetIcon(icon.Bytes(look, badge))

	// The sign.
	signText := "Sign: not connected"
	switch {
	case a.pairing != nil:
		signText = "Sign: waiting for you to confirm code " + a.pairing.Code
	case connected && a.syncErr != nil:
		signText = "Sign: can't reach OnAir"
	case connected && a.sign == nil:
		signText = "Sign: checking…"
	case connected:
		signText = "Sign: " + describeSign(*a.sign)
	case a.syncErr != nil:
		signText = "Sign: " + a.syncErr.Error()
	}
	a.signLine.SetTitle(signText)
	systray.SetTooltip("OnAir Notifier · " + strings.TrimPrefix(signText, "Sign: "))
	if connected && a.sign != nil {
		if a.sign.Live() {
			a.toggle.SetTitle("Turn off")
		} else {
			a.toggle.SetTitle("Go ON AIR")
		}
		a.toggle.Show()
	} else {
		a.toggle.Hide()
	}
	// While pairing, the code sits beside the icon: the menu closes when
	// Connect… is clicked, and the code is needed to check against the sign.
	// (macOS and Linux show it; Windows trays have no text, but the tooltip does.)
	if a.pairing != nil {
		systray.SetTitle(a.pairing.Code)
	} else {
		systray.SetTitle("")
	}
	switch {
	case a.pairing != nil:
		a.connect.SetTitle("Code " + a.pairing.Code + ": open the sign to confirm")
	case connected:
		a.connect.SetTitle("Disconnect this computer")
	default:
		a.connect.SetTitle("Connect to OnAir…")
	}

	// This computer.
	text := "This computer: not on a call"
	switch {
	case a.detectDead:
		text = "This computer: can't watch the mic or camera"
	case paused:
		text = "This computer: paused until " + a.cfg.PausedUntil.Format("15:04")
	case onCall:
		text = "This computer: on a call"
	}
	a.status.SetTitle(text)
	if a.detectErr != nil {
		a.status.SetTooltip(a.detectErr.Error())
	}
	if inUse := a.watcher.InUse(); len(inUse) > 0 {
		names := make([]string, len(inUse))
		for i, d := range inUse {
			names[i] = d.Name
		}
		a.devices.SetTitle("In use: " + strings.Join(names, ", "))
		a.devices.Show()
	} else {
		a.devices.Hide()
	}
	if paused {
		a.pause.SetTitle("Resume")
	} else {
		a.pause.SetTitle("Pause for 1 hour")
	}
	mode := a.watcher.Mode()
	check(a.micOrCam, mode == watch.MicOrCamera)
	check(a.camOnly, mode == watch.CameraOnly)
	check(a.login, autostart.Enabled())
}

// describeSign says what the sign shows, like its own control panel.
func describeSign(s api.Sign) string {
	switch {
	case s.Status == "live" && s.Reason == "switch":
		return "ON AIR, switched on"
	case s.Status == "live" && s.Reason == "call" && s.CallFrom != "":
		return "ON AIR, on a call (" + s.CallFrom + ")"
	case s.Status == "live" && s.Reason == "meeting" && s.EndsAt != nil:
		return "ON AIR, meeting ends " + s.EndsAt.Local().Format("15:04")
	case s.Status == "live":
		return "ON AIR"
	case s.Status == "soon" && s.StartsAt != nil:
		return "meeting at " + s.StartsAt.Local().Format("15:04")
	}
	return "off"
}

func check(m *systray.MenuItem, on bool) {
	if on {
		m.Check()
	} else {
		m.Uncheck()
	}
}

// Update checks: shortly after starting (not straight away, so a login burst
// stays light), then once a day.
const (
	updateFirstCheck = time.Minute
	updateEvery      = 24 * time.Hour
)

// updateLoop looks for a newer release and, when there is one, shows
// "Update available" in the menu. It only offers the download.
func (a *app) updateLoop() {
	time.Sleep(updateFirstCheck)
	client := &http.Client{Timeout: 15 * time.Second}
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		r, err := update.Check(ctx, client, a.serverURL(), api.Version)
		cancel()
		switch {
		case err != nil:
			log.Printf("update check: %v", err)
		case r != nil:
			a.mu.Lock()
			isNew := a.latest == nil || a.latest.Version != r.Version
			a.latest = r
			a.mu.Unlock()
			if isNew {
				log.Printf("update available: %s", r.Version)
				remote.Send(remotelog.Info, "update available: "+r.Version, map[string]any{"event": "update available"})
				a.updateItem.SetTitle("Update available: version " + r.Version + "…")
				a.updateItem.Show()
			}
		}
		time.Sleep(updateEvery)
	}
}
