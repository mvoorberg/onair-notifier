// Package api talks to the OnAir server: pairing this computer with a
// person's sign, reporting calls, and switching the sign on and off.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// ErrDisconnected means the token no longer works: the computer was
// disconnected on the sign, or the account was deleted. Pair again.
var ErrDisconnected = errors.New("this computer is no longer connected to OnAir")

// ErrExpired means the pairing code ran out or was turned down.
var ErrExpired = errors.New("the code expired or was cancelled")

// Version is sent in the User-Agent.
var Version = "dev"

// Client talks to one OnAir server. Token is empty until paired.
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

// New makes a client for the server at base (for example https://on-air.binaryops.net).
func New(base, token string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Sign is what the sign shows.
type Sign struct {
	Status   string     `json:"status"` // idle, soon or live
	Reason   string     `json:"reason"` // switch, call or meeting, when live
	EndsAt   *time.Time `json:"endsAt"`
	StartsAt *time.Time `json:"startsAt"`
	CallFrom string     `json:"callFrom"`
	ForceOn  bool       `json:"forceOn"`
	Account  string     `json:"account"`
}

// Live reports whether the sign is ON AIR.
func (s Sign) Live() bool { return s.Status == "live" }

// Pairing is a code waiting to be confirmed on the sign.
type Pairing struct {
	ID        string `json:"pairId"`
	Code      string `json:"code"`
	URL       string `json:"url"`
	ExpiresIn int    `json:"expiresIn"`
}

// StartPairing asks for a code to show. name is this computer's name.
func (c *Client) StartPairing(ctx context.Context, name string) (Pairing, error) {
	var p Pairing
	err := c.do(ctx, http.MethodPost, "/api/helper/pair", map[string]string{"name": name, "platform": runtime.GOOS}, &p)
	if err == nil && (p.ID == "" || p.Code == "") {
		err = errors.New("the server sent an empty pairing")
	}
	return p, err
}

// CheckPairing returns the token once the code is confirmed, "" while it's
// still waiting, or ErrExpired.
func (c *Client) CheckPairing(ctx context.Context, id string) (string, error) {
	var r struct {
		Status string `json:"status"`
		Token  string `json:"token"`
	}
	err := c.do(ctx, http.MethodGet, "/api/helper/pair/"+url.PathEscape(id), nil, &r)
	var he *httpError
	if errors.As(err, &he) && he.status == http.StatusNotFound {
		return "", ErrExpired
	}
	if err != nil {
		return "", err
	}
	if r.Status == "connected" && r.Token != "" {
		return r.Token, nil
	}
	return "", nil
}

// State reports whether this computer is on a call, and returns what the sign
// shows. It's also the heartbeat: send it every few seconds. ended says the
// last call was hung up (not set aside by a quit, pause or mode change): the
// sign then ends the calendar meeting that call was for. It's ignored while
// inCall is true.
func (c *Client) State(ctx context.Context, inCall, ended bool) (Sign, error) {
	body := map[string]bool{"inCall": inCall}
	if ended && !inCall {
		body["ended"] = true
	}
	var s Sign
	err := c.do(ctx, http.MethodPut, "/api/helper/state", body, &s)
	return s, err
}

// Switch is the sign's Go ON AIR (on) or Turn off (off).
func (c *Client) Switch(ctx context.Context, on bool) (Sign, error) {
	var s Sign
	err := c.do(ctx, http.MethodPut, "/api/helper/switch", map[string]bool{"on": on}, &s)
	return s, err
}

// Disconnect forgets this computer on the server; the token stops working.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/api/helper", nil, nil)
}

type httpError struct {
	status int
	code   string
}

func (e *httpError) Error() string {
	if e.code != "" {
		return fmt.Sprintf("OnAir answered %d (%s)", e.status, e.code)
	}
	return fmt.Sprintf("OnAir answered %d", e.status)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OnAir-Notifier/"+Version+" ("+runtime.GOOS+")")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized && c.Token != "" {
		return ErrDisconnected
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(res.Body).Decode(&e)
		return &httpError{status: res.StatusCode, code: e.Error}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
