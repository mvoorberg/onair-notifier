package api

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// ErrNoEvents means the server has no event stream (it is older than this
// notifier): keep polling, and look again much later.
var ErrNoEvents = errors.New("the server has no event stream")

// eventsIdle is how long the stream may stay silent before it counts as dead.
// The server sends a heartbeat every 25 seconds.
const eventsIdle = 70 * time.Second

// Events holds the server's event stream (GET /api/events) open and calls
// onOpen once it is connected and onChange whenever what the sign shows may
// have changed: a switch, a skip, or a call starting or ending, made anywhere.
// It returns when the stream ends: ctx is cancelled, the connection drops or
// falls silent, ErrDisconnected for a token that no longer works, or
// ErrNoEvents for a server without the stream. Callers reconnect.
func (c *Client) Events(ctx context.Context, onOpen, onChange func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/api/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OnAir-Notifier/"+Version+" ("+runtime.GOOS+")")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	// Not c.HTTP: its timeout covers the whole response, and this one stays open.
	// The idle watchdog below stands in for it.
	res, err := c.streamHTTP().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return ErrDisconnected
	case res.StatusCode == http.StatusNotFound:
		return ErrNoEvents
	case res.StatusCode != http.StatusOK:
		return &httpError{status: res.StatusCode}
	case !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream"):
		return ErrNoEvents
	}
	if onOpen != nil {
		onOpen()
	}

	idle := time.AfterFunc(eventsIdle, cancel)
	defer idle.Stop()
	return readEvents(res.Body, func() { idle.Reset(eventsIdle) }, func(event string) {
		if event == "change" && onChange != nil {
			onChange()
		}
	})
}

// streamHTTP is c.HTTP's transport without its overall timeout.
func (c *Client) streamHTTP() *http.Client {
	if c.HTTP == nil {
		return &http.Client{}
	}
	return &http.Client{Transport: c.HTTP.Transport}
}

// readEvents reads Server-Sent Events from r until it ends, calling alive for
// every line (heartbeats included) and dispatch with each event's name.
// Data is not needed: every event means "ask again".
func readEvents(r io.Reader, alive func(), dispatch func(event string)) error {
	sc := bufio.NewScanner(r)
	event, pending := "", false
	for sc.Scan() {
		alive()
		line := sc.Text()
		switch {
		case line == "":
			if pending {
				if event == "" {
					event = "message"
				}
				dispatch(event)
			}
			event, pending = "", false
		case strings.HasPrefix(line, ":"): // a comment: the heartbeat
		case strings.HasPrefix(line, "event:"):
			event, pending = strings.TrimSpace(strings.TrimPrefix(line, "event:")), true
		case strings.HasPrefix(line, "data:"):
			pending = true
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.EOF
}
