package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// exitError makes runr exit with code. Its err, if any, is printed first;
// without one runr exits silently, e.g. with the code of a command it ran.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit code %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

// withCode wraps err (if not nil) so that runr exits with code.
func withCode(code int, err error) error {
	if err == nil {
		return nil
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return err
	}
	return &exitError{code: code, err: err}
}

// child is a command runr runs in the foreground: runr capture's and
// runr exec's.
type child struct {
	args   []string // argv; no shell
	dir    string   // "": runr's
	env    []string // nil: runr's
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

// run runs the command and returns its exit code; on Unix a command ended
// by a signal gives 128 + the signal's number, as in a shell. Ctrl+C goes
// to the command alone while it runs: runr catches it (a caught signal,
// unlike an ignored one, is reset for the command). err is set only if the
// command couldn't be started; code is then 127 if it wasn't found, 126
// otherwise, as in a shell.
func (c child) run() (code int, err error) {
	cmd := exec.Command(c.args[0], c.args[1:]...)
	cmd.Dir, cmd.Env = c.dir, c.env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.stdin, c.stdout, c.stderr

	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return 127, err
		}
		return 126, err
	}
	err = cmd.Wait()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &ee):
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return ee.ExitCode(), nil
	default:
		return 1, nil // e.g. copying its output failed; it ran
	}
}
