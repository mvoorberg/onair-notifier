package config

import (
	"testing"
	"time"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	c, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "" || c.StartAtLogin != nil || c.ServerURL() != DefaultServer {
		t.Fatalf("got %+v", c)
	}
}

func TestSaveThenLoad(t *testing.T) {
	dir := t.TempDir()
	yes := true
	until := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	want := Config{Mode: "camera", StartAtLogin: &yes, PausedUntil: until, Server: "http://localhost:3000"}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != want.Mode || got.StartAtLogin == nil || !*got.StartAtLogin ||
		!got.PausedUntil.Equal(until) || got.ServerURL() != want.Server {
		t.Fatalf("got %+v", got)
	}
	if !got.Paused(until.Add(-time.Minute)) || got.Paused(until) {
		t.Fatal("Paused is wrong around PausedUntil")
	}
}
