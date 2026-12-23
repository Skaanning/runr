//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Skaanning/runr/internal/config"
)

// startCaptureSession runs api, which answers a request once the file req
// appears in dir, and worker, which runs a job for 1.5s once job appears.
func startCaptureSession(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	poll := func(file, then string) string {
		return "while :; do if [ -f " + filepath.Join(dir, file) + " ]; then rm " + filepath.Join(dir, file) + "; " + then + "; fi; sleep 0.02; done"
	}
	sess := startSessionWith(t, map[string]*config.Project{
		"api":    {Cmd: "echo api up; " + poll("req", "echo 'GET /orders 500'; echo 'ERROR orders failed'")},
		"worker": {Cmd: "echo worker up; " + poll("job", "echo 'job 1 started'; sleep 1.5; echo 'job 1 done'")},
	}, "api", "worker")
	waitOutput(t, sess.out, "│ api up")
	waitOutput(t, sess.out, "│ worker up")
	return dir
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

func TestCaptureCommand(t *testing.T) {
	dir := startCaptureSession(t)
	request := "touch " + filepath.Join(dir, "req") + "; sleep 0.3; echo responded"

	out, errOut, err := run(t, "capture", "api", "--", "sh", "-c", request)
	if err != nil {
		t.Fatalf("%v; stderr %q", err, errOut)
	}
	want := "responded\n── logged by api ──\n"
	if !strings.HasPrefix(out, want) || !strings.Contains(out, "│ GET /orders 500\n") || !strings.Contains(out, "│ ERROR orders failed\n") ||
		strings.Contains(out, "api up") || strings.Contains(out, "starting:") || strings.Count(out, "\n") != 4 {
		t.Errorf("out:\n%s", out)
	}

	// Errors only; -n; nothing logged; the command's exit code.
	if out := mustRun(t, "capture", "api", "--errors", "--", "sh", "-c", request); !strings.HasPrefix(out, "responded\n── logged by api ──\n") || strings.Count(out, "│") != 1 || !strings.HasSuffix(out, "│ ERROR orders failed\n") {
		t.Errorf("--errors:\n%s", out)
	}
	out, errOut, err = run(t, "capture", "api", "-n", "1", "--", "sh", "-c", request)
	if err != nil || strings.Count(out, "│") != 1 || !strings.Contains(out, "ERROR orders failed") || errOut != "runr: 1 earlier lines left out; -n 0 prints all\n" {
		t.Errorf("-n 1: %v\n%s\nstderr %q", err, out, errOut)
	}
	out, _, err = run(t, "capture", "api", "--", "sh", "-c", "echo failing; exit 3")
	if code := exitCode(err); code != 3 || err.Error() != "exit code 3" || out != "failing\n── nothing logged by api ──\n" {
		t.Errorf("exit 3: code %d, err %v, out %q", code, err, out)
	}
	out, _, _ = run(t, "capture", "api", "--errors", "--", "true")
	if out != "── no errors logged by api ──\n" {
		t.Errorf("no errors: %q", out)
	}

	// A group, and all projects.
	mustRun(t, "group", "create", "backend", "api", "worker")
	out = mustRun(t, "capture", "backend", "--", "sh", "-c", request)
	if !strings.HasPrefix(out, "responded\n── logged by api, worker ──\n") || !strings.Contains(out, "api    │ GET /orders 500") {
		t.Errorf("group:\n%s", out)
	}
	if out := mustRun(t, "capture", "--", "true"); out != "── nothing logged by the session ──\n" {
		t.Errorf("all: %q", out)
	}

	// runr's own errors: 2, and the command doesn't run.
	marker := filepath.Join(dir, "ran")
	for _, c := range []struct {
		args []string
		err  string
	}{
		{[]string{"capture", "web", "--", "touch", marker}, "not in the running session: web"},
		{[]string{"capture", "api", "--until", "x", "--settle", "1s", "--", "touch", marker}, "--settle can't be used with --until"},
		{[]string{"capture", "api", "--timeout", "1s", "--", "touch", marker}, "--timeout needs --until"},
		{[]string{"capture", "api", "--until", "(", "--", "touch", marker}, "--until: error parsing regexp"},
		{[]string{"capture", "api", "-n", "-1", "--", "touch", marker}, "--lines can't be negative"},
	} {
		_, _, err := run(t, c.args...)
		wantErr(t, err, c.err)
		if code := exitCode(err); code != 2 {
			t.Errorf("%v: exit code %d", c.args, code)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the command ran despite an error")
	}
}

func TestCaptureUntil(t *testing.T) {
	dir := startCaptureSession(t)
	enqueue := "touch " + filepath.Join(dir, "job")

	// The job ends 1.5s after the command: the settle time alone misses it,
	// --until waits for it.
	out := mustRun(t, "capture", "worker", "--", "sh", "-c", enqueue+"; sleep 0.1")
	if strings.Contains(out, "job 1 done") {
		t.Errorf("without --until the job's end came in time?\n%s", out)
	}
	time.Sleep(2 * time.Second) // that job ends
	start := time.Now()
	out = mustRun(t, "capture", "worker", "--until", "^job .* done$", "--", "sh", "-c", enqueue)
	if !strings.Contains(out, "│ job 1 started\n") || !strings.HasSuffix(out, "│ job 1 done\n") {
		t.Errorf("--until:\n%s", out)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("--until took %v", d)
	}

	// A line that matched while the command ran counts.
	out = mustRun(t, "capture", "worker", "--until", "started", "--timeout", "2s", "--", "sh", "-c", enqueue+"; sleep 0.8")
	if !strings.Contains(out, "│ job 1 started\n") {
		t.Errorf("match during the command:\n%s", out)
	}

	// No match: the lines so far, an error, exit code 1 (the command's if
	// it failed).
	time.Sleep(2 * time.Second) // the last job's "done" mustn't come in now
	out, _, err := run(t, "capture", "worker", "--until", "never", "--timeout", "300ms", "--", "true")
	wantErr(t, err, `no line matched "never" within 300ms after the command exited`)
	if code := exitCode(err); code != 1 || out != "── nothing logged by worker ──\n" {
		t.Errorf("timeout: code %d, out %q", code, out)
	}
	_, errOut, err := run(t, "capture", "worker", "--until", "never", "--timeout", "300ms", "--", "sh", "-c", "exit 4")
	if code := exitCode(err); code != 4 || !strings.Contains(errOut, `runr: no line matched "never"`) {
		t.Errorf("timeout after a failure: code %d, stderr %q", code, errOut)
	}
}
