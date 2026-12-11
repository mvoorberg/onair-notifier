// Package deviceid gives this install a lasting, random ID, so logs from one
// computer can be told apart from another's (host names repeat and change).
// It is made up on first use, not read from the hardware, so it identifies
// the install and nothing else; deleting the file makes a new one.
package deviceid

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// File is the ID's file name, in the notifier's config folder.
const File = "device-id"

var valid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Get returns the ID kept in dir, making and saving one if there is none (or
// the file is damaged). If it can't be saved, it still returns a new ID, good
// for this run, along with the error.
func Get(dir string) (string, error) {
	p := filepath.Join(dir, File)
	if b, err := os.ReadFile(p); err == nil {
		if id := strings.TrimSpace(string(b)); valid.MatchString(id) {
			return id, nil
		}
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return id, err
	}
	return id, os.WriteFile(p, []byte(id+"\n"), 0o600)
}

// newID makes a random (version 4) UUID.
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
