package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadEvents(t *testing.T) {
	stream := "retry: 5000\n\n: keep-alive\n\nevent: change\ndata: {\"version\":\"a-1\"}\n\nevent: other\ndata: x\n\nevent: change\ndata: {}\n\n"
	var got []string
	lines := 0
	err := readEvents(strings.NewReader(stream), func() { lines++ }, func(e string) { got = append(got, e) })
	if !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v, want EOF", err)
	}
	if want := []string{"change", "other", "change"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if lines == 0 {
		t.Fatal("alive was never called")
	}
}

func TestEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ": keep-alive\n\nevent: change\ndata: {}\n\nevent: change\ndata: {}\n\n")
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	opened, changes := 0, 0
	New(srv.URL, "tok").Events(ctx, func() { opened++ }, func() { changes++ })
	if opened != 1 || changes != 2 {
		t.Fatalf("opened %d, changes %d; want 1 and 2", opened, changes)
	}

	if err := New(srv.URL, "wrong").Events(ctx, nil, nil); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("bad token: %v, want ErrDisconnected", err)
	}
	if err := New(srv.URL+"/old", "tok").Events(ctx, nil, nil); !errors.Is(err, ErrNoEvents) {
		t.Fatalf("no stream: %v, want ErrNoEvents", err)
	}
}
