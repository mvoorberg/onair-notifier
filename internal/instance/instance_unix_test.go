//go:build linux || darwin

package instance

import (
	"os"
	"os/exec"
	"testing"
)

// The lock is per process, so the second attempt runs in a child process.
func TestSecondCopyIsRefused(t *testing.T) {
	if dir := os.Getenv("INSTANCE_TEST_DIR"); dir != "" {
		if err := Lock(dir); err == ErrRunning {
			os.Exit(3)
		}
		os.Exit(0)
	}
	dir := t.TempDir()
	if err := Lock(dir); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestSecondCopyIsRefused")
	cmd.Env = append(os.Environ(), "INSTANCE_TEST_DIR="+dir)
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 3 {
		t.Fatalf("second copy: %v, want exit 3 (already running)", err)
	}
}
