package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestChildRun(t *testing.T) {
	for _, want := range []int{0, 3} {
		t.Setenv(exitEnv, strconv.Itoa(want))
		var out bytes.Buffer
		code, err := child{args: []string{os.Args[0]}, stdout: &out, stderr: &out}.run()
		if err != nil || code != want || out.String() != "child ran\n" && out.String() != "child ran\r\n" {
			t.Errorf("want %d: code %d, err %v, out %q", want, code, err, out.String())
		}
	}
	code, err := child{args: []string{filepath.Join(t.TempDir(), "no-such-command")}}.run()
	if code != 127 || err == nil {
		t.Errorf("missing command: code %d, err %v", code, err)
	}
}

// TestExitCodes runs runr's main: errors exit 1 unless they say otherwise,
// e.g. runr capture's 2.
func TestExitCodes(t *testing.T) {
	testEnv(t)
	cases := []struct {
		args []string
		code int
		err  string
	}{
		{[]string{"status"}, 1, "runr: no runr session is running"},
		{[]string{"capture", "api", "--", "true"}, 2, "runr: no runr session is running"},
		{[]string{"capture", "api"}, 2, "runr: give the command after --"},
		{[]string{"capture", "--bogus", "--", "true"}, 2, "runr: unknown flag: --bogus"},
	}
	for _, c := range cases {
		cmd := exec.Command(os.Args[0], c.args...)
		cmd.Env = append(os.Environ(), mainEnv+"=1")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != c.code || !strings.HasPrefix(stderr.String(), c.err) {
			t.Errorf("runr %s: %v, stderr %q; want code %d, %q", strings.Join(c.args, " "), err, stderr.String(), c.code, c.err)
		}
	}
}

// exitCode returns the code runr would exit with after err.
func exitCode(err error) int {
	var ee *exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.code
	}
	return 1
}
