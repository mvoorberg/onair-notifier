//go:build !windows

package main

import (
	"bytes"
	"errors"
	"os/exec"
)

// runDialog runs a dialog program until it exits or done closes, which kills
// it. It returns the program's exit code and what it printed. A program that
// couldn't run at all is an error; a non-zero exit is not.
func runDialog(cmd *exec.Cmd, done <-chan struct{}) (code int, out string, err error) {
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if err := cmd.Start(); err != nil {
		return 0, "", err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err = <-exited:
	case <-done:
		cmd.Process.Kill()
		<-exited
		return 0, "", nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), buf.String(), nil
	}
	return 0, buf.String(), err
}
