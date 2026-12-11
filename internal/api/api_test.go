package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fake is a tiny stand-in for the OnAir server's helper routes.
func fake(t *testing.T) *httptest.Server {
	confirmed := false
	inCall := false
	mux := http.NewServeMux()
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("POST /api/helper/pair", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		json.NewDecoder(r.Body).Decode(&b)
		if b["name"] != "box" || b["platform"] == "" {
			t.Errorf("pair body %v", b)
		}
		json.NewEncoder(w).Encode(map[string]any{"pairId": "p1", "code": "ABC-DEF", "url": "http://x/?pair=ABC-DEF", "expiresIn": 600})
	})
	mux.HandleFunc("GET /api/helper/pair/{id}", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.PathValue("id") != "p1":
			w.WriteHeader(http.StatusNotFound)
		case !confirmed:
			confirmed = true
			json.NewEncoder(w).Encode(map[string]string{"status": "pending"})
		default:
			json.NewEncoder(w).Encode(map[string]string{"status": "connected", "token": "tok"})
		}
	})
	mux.HandleFunc("PUT /api/helper/state", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var b map[string]bool
		json.NewDecoder(r.Body).Decode(&b)
		inCall = b["inCall"]
		status, reason := "idle", ""
		if inCall {
			status, reason = "live", "call"
		}
		json.NewEncoder(w).Encode(map[string]any{"status": status, "reason": reason, "callFrom": "box"})
	})
	mux.HandleFunc("PUT /api/helper/switch", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var b map[string]bool
		json.NewDecoder(r.Body).Decode(&b)
		status := "idle"
		if b["on"] {
			status = "live"
		}
		json.NewEncoder(w).Encode(map[string]any{"status": status, "reason": "switch", "forceOn": b["on"]})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestPairThenReport(t *testing.T) {
	ctx := context.Background()
	srv := fake(t)
	c := New(srv.URL+"/", "")
	p, err := c.StartPairing(ctx, "box")
	if err != nil || p.Code != "ABC-DEF" {
		t.Fatalf("StartPairing: %+v, %v", p, err)
	}
	if tok, err := c.CheckPairing(ctx, p.ID); tok != "" || err != nil {
		t.Fatalf("first check: %q, %v (want pending)", tok, err)
	}
	tok, err := c.CheckPairing(ctx, p.ID)
	if tok != "tok" || err != nil {
		t.Fatalf("second check: %q, %v", tok, err)
	}
	if _, err := c.CheckPairing(ctx, "nope"); !errors.Is(err, ErrExpired) {
		t.Fatalf("unknown pairing: %v", err)
	}

	c.Token = tok
	s, err := c.State(ctx, true)
	if err != nil || !s.Live() || s.Reason != "call" || s.CallFrom != "box" {
		t.Fatalf("State: %+v, %v", s, err)
	}
	s, err = c.Switch(ctx, true)
	if err != nil || !s.Live() || !s.ForceOn {
		t.Fatalf("Switch: %+v, %v", s, err)
	}

	c.Token = "wrong"
	if _, err := c.State(ctx, false); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("bad token: %v", err)
	}
}
