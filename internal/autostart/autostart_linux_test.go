package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuoteExec(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/bin/onair-notifier":  "/usr/bin/onair-notifier",
		"/home/a b/onair-notifier": `"/home/a b/onair-notifier"`,
		`/x/$HOME/"q"`:             `"/x/\\$HOME/\\"q\\""`,
		`C:\odd`:                   `"C:\\\\odd"`,
		"/opt/100%/onair-notifier": `"/opt/100%%/onair-notifier"`,
	} {
		if got := quoteExec(in); got != want {
			t.Errorf("quoteExec(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestEnableDisable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if Enabled() {
		t.Fatal("enabled before Enable")
	}
	if err := Enable("/opt/On Air/onair-notifier"); err != nil {
		t.Fatal(err)
	}
	if !Enabled() {
		t.Fatal("not enabled after Enable")
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "autostart", fileName))
	if !strings.Contains(string(b), `Exec="/opt/On Air/onair-notifier"`+"\n") {
		t.Fatalf("entry:\n%s", b)
	}
	if err := Disable(); err != nil {
		t.Fatal(err)
	}
	if Enabled() {
		t.Fatal("still enabled after Disable")
	}
	if err := Disable(); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
}
