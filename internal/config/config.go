// Package config keeps OnAir Notifier's settings in a small JSON file in the
// operating system's config folder (~/.config/onair-notifier on Linux).
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// DefaultServer is the OnAir sign the notifier talks to.
const DefaultServer = "https://on-air.binaryops.net"

// Config is everything the notifier remembers between runs.
type Config struct {
	// Mode is "mic-or-camera" or "camera".
	Mode string `json:"mode,omitempty"`
	// StartAtLogin is nil until the first run decides it (on by default).
	StartAtLogin *bool `json:"startAtLogin,omitempty"`
	// PausedUntil, while in the future, stops the notifier from reporting calls.
	PausedUntil time.Time `json:"pausedUntil,omitzero"`
	// Server is the sign's address; empty means DefaultServer.
	Server string `json:"server,omitempty"`
}

// ServerURL is the sign's address.
func (c Config) ServerURL() string {
	if c.Server != "" {
		return c.Server
	}
	return DefaultServer
}

// Paused reports whether a pause is still running.
func (c Config) Paused(now time.Time) bool { return now.Before(c.PausedUntil) }

// Dir is the notifier's config folder.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "onair-notifier"), nil
}

// Path is the settings file, in dir (or Dir() when dir is empty).
func Path(dir string) (string, error) {
	if dir == "" {
		var err error
		if dir, err = Dir(); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads the settings. A missing file gives the defaults, without error.
func Load(dir string) (Config, error) {
	var c Config
	p, err := Path(dir)
	if err != nil {
		return c, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// Save writes the settings, replacing the file in one step so a crash can't
// leave half a file.
func Save(dir string, c Config) error {
	p, err := Path(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}
