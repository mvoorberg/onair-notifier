// Package remotelog sends notable events (start-up, menu clicks, problems,
// crashes) to LogMonster, so problems on other people's computers can be seen.
// It never sends call state or which apps use the mic or camera.
//
// Sending is in the background and never blocks the app: events queue, are
// posted one at a time, and are dropped if the queue is full or more than
// MaxPerHour have gone out in the last hour.
package remotelog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"
)

// Key is the LogMonster ingest key, stamped in at build time with
//
//	-ldflags "-X github.com/mvoorberg/onair-notifier/internal/remotelog.Key=..."
//
// Without it nothing is sent.
var Key = ""

// Endpoint is LogMonster's ingest URL; the key is appended.
const Endpoint = "https://api.logmonster.net/api/v1/log/"

// Levels, as LogMonster (and pino) number them.
const (
	Info  = 30
	Warn  = 40
	Error = 50
	Fatal = 60
)

// Attributes are the only keys LogMonster stores, and whether each is a
// string (at most 255 characters), text (any length) or an integer. Send drops
// any other key, so put extra detail in "object" as stringified JSON.
var Attributes = map[string]kind{
	"level": integer, "duration": integer,
	"message": text, "stack": text, "object": text,
	"origin": str255, "tenant": str255, "agent": str255, "app": str255,
	"host": str255, "instance": str255, "event": str255, "pid": str255,
	"trace": str255, "error": str255, "created": str255,
}

type kind int

const (
	str255 kind = iota
	text
	integer
)

// MaxPerHour caps what one run sends, so a flapping network can't flood it.
const MaxPerHour = 30

// Logger posts events to one URL. A nil *Logger does nothing, so callers
// needn't check whether remote logging is on.
type Logger struct {
	url    string
	base   map[string]any // sent with every event
	client *http.Client
	queue  chan map[string]any
	wg     sync.WaitGroup // events queued or being posted

	mu      sync.Mutex
	window  time.Time // start of the current hour
	sent    int       // events let through in it
	dropped int       // events dropped since the last one sent
	now     func() time.Time
}

// New starts a logger posting to url with base fields on every event. It
// returns nil (a no-op logger) when url is empty.
func New(url string, base map[string]any) *Logger {
	if url == "" {
		return nil
	}
	l := &Logger{
		url:    url,
		base:   base,
		client: &http.Client{Timeout: 10 * time.Second},
		queue:  make(chan map[string]any, 32),
		now:    time.Now,
	}
	go l.run()
	return l
}

// URL is the ingest URL for key, or "" when there's no key.
func URL(key string) string {
	if key == "" {
		return ""
	}
	return Endpoint + key
}

// Send queues an event. fields may be nil; they override the base fields.
// Keys outside Attributes are dropped (and logged here); strings are cut to
// fit, and other values sent as strings where LogMonster wants one.
func (l *Logger) Send(level int, message string, fields map[string]any) {
	if l == nil {
		return
	}
	l.mu.Lock()
	now := l.now()
	if now.Sub(l.window) >= time.Hour {
		l.window, l.sent = now, 0
	}
	if l.sent >= MaxPerHour {
		l.dropped++
		l.mu.Unlock()
		return
	}
	ev := make(map[string]any, len(l.base)+len(fields)+4)
	for k, v := range l.base {
		ev[k] = v
	}
	ev["level"] = level
	ev["message"] = message
	ev["created"] = now.UTC().Format(time.RFC3339Nano)
	for k, v := range fields {
		ev[k] = v
	}
	if l.dropped > 0 {
		ev["message"] = fmt.Sprintf("%s (%d earlier events not sent)", message, l.dropped)
	}
	fit(ev)
	l.wg.Add(1)
	select {
	case l.queue <- ev:
		l.sent++
		l.dropped = 0
	default:
		l.wg.Done()
		l.dropped++
	}
	l.mu.Unlock()
}

// fit makes ev match Attributes.
func fit(ev map[string]any) {
	for k, v := range ev {
		kd, ok := Attributes[k]
		if !ok {
			log.Printf("remote log: dropping %q, which LogMonster doesn't store", k)
			delete(ev, k)
			continue
		}
		if kd == integer {
			continue
		}
		s, ok := v.(string)
		if !ok {
			s = fmt.Sprint(v)
		}
		if kd == str255 && utf8.RuneCountInString(s) > 255 {
			s = string([]rune(s)[:254]) + "…"
		}
		ev[k] = s
	}
}

// Flush waits up to timeout for queued events to go, for use before quitting.
func (l *Logger) Flush(timeout time.Duration) {
	if l == nil {
		return
	}
	done := make(chan struct{})
	go func() { l.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func (l *Logger) run() {
	for ev := range l.queue {
		if err := l.post(ev); err != nil {
			// Only to the local log: reporting it remotely could loop.
			log.Printf("remote log: %v", err)
		}
		l.wg.Done()
	}
}

func (l *Logger) post(ev map[string]any) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	resp, err := l.client.Post(l.url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// A stored event answers 204; errors answer JSON { error, statusCode }.
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(msg))
	}
	return nil
}
