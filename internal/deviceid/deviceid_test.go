package deviceid

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetKeepsTheID(t *testing.T) {
	dir := t.TempDir()
	first, err := Get(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !valid.MatchString(first) {
		t.Fatalf("ID %q isn't a version 4 UUID", first)
	}
	second, err := Get(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Errorf("second Get = %q, want the saved %q", second, first)
	}
	fi, err := os.Stat(filepath.Join(dir, File))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestGetReplacesADamagedFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte("not an id"), 0o600)
	id, err := Get(dir)
	if err != nil || !valid.MatchString(id) {
		t.Fatalf("Get = %q, %v; want a new ID", id, err)
	}
}

func TestIDsDiffer(t *testing.T) {
	a, _ := newID()
	b, _ := newID()
	if a == b {
		t.Errorf("two new IDs are both %q", a)
	}
}
