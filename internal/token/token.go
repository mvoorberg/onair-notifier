// Package token keeps this computer's OnAir token in the system's keychain:
// the macOS Keychain, Windows Credential Manager, or the Secret Service
// (GNOME Keyring, KWallet) on Linux. Where there's no keychain it falls back to
// a file only this user can read, in the notifier's config folder.
package token

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const service = "OnAir Notifier"

// Store keeps one token per OnAir server, so a development server's token
// never mixes with the real one.
type Store struct {
	// Dir is where the fallback file goes.
	Dir string
}

// Get returns the token for server, or "" if this computer isn't paired with it.
func (s Store) Get(server string) (string, error) {
	tok, err := keyring.Get(service, server)
	if err == nil {
		return tok, nil
	}
	b, ferr := os.ReadFile(s.file(server))
	if ferr == nil {
		return strings.TrimSpace(string(b)), nil
	}
	if errors.Is(err, keyring.ErrNotFound) && errors.Is(ferr, fs.ErrNotExist) {
		return "", nil
	}
	if errors.Is(ferr, fs.ErrNotExist) {
		return "", err
	}
	return "", ferr
}

// Set saves the token for server.
func (s Store) Set(server, tok string) error {
	if err := keyring.Set(service, server, tok); err == nil {
		os.Remove(s.file(server))
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.file(server), []byte(tok+"\n"), 0o600)
}

// Delete forgets the token for server.
func (s Store) Delete(server string) error {
	err := keyring.Delete(service, server)
	if errors.Is(err, keyring.ErrNotFound) {
		err = nil
	}
	if ferr := os.Remove(s.file(server)); ferr != nil && !errors.Is(ferr, fs.ErrNotExist) {
		return ferr
	}
	return err
}

func (s Store) file(server string) string {
	sum := sha256.Sum256([]byte(server))
	return filepath.Join(s.Dir, "token-"+hex.EncodeToString(sum[:6]))
}
