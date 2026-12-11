package autostart

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Linux uses an XDG autostart entry: ~/.config/autostart/onair-notifier.desktop.

const fileName = "onair-notifier.desktop"

func entryPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "autostart", fileName), nil
}

// Supported reports whether start at login works here.
func Supported() bool { return true }

// Enabled reports whether the notifier starts at login.
func Enabled() bool {
	p, err := entryPath()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	// Desktops treat Hidden=true as "deleted" and the GNOME key as "off".
	s := string(b)
	return !strings.Contains(s, "\nHidden=true") && !strings.Contains(s, "\nX-GNOME-Autostart-enabled=false")
}

// Enable starts exe (with args) at login.
func Enable(exe string, args ...string) error {
	p, err := entryPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(desktopEntry(exe, args)), 0o644)
}

// Disable stops the notifier starting at login.
func Disable() error {
	p, err := entryPath()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func desktopEntry(exe string, args []string) string {
	cmd := quoteExec(exe)
	for _, a := range args {
		cmd += " " + quoteExec(a)
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=OnAir Notifier\n" +
		"Comment=Lights your OnAir sign while you're on a call\n" +
		"Exec=" + cmd + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

// quoteExec quotes one argument for a desktop entry's Exec key: inside double
// quotes, the characters " ` $ and \ are escaped with a backslash, and the key
// value's own escaping doubles each backslash again. % starts a field code, so
// it is written %%.
func quoteExec(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n\"'\\><~|&;$*?#()`%=") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '`', '$':
			b.WriteString(`\\`)
			b.WriteRune(r)
		case '\\':
			b.WriteString(`\\\\`)
		case '%':
			b.WriteString("%%")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
