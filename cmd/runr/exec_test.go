package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Skaanning/runr/internal/config"
)

// saveProjects writes a config with projects for the commands to read.
func saveProjects(t *testing.T, projects map[string]*config.Project) {
	t.Helper()
	path := testEnv(t)
	cfg := config.New()
	for name, p := range projects {
		cfg.Projects[name] = p
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
}

// execLines runs runr exec with the test binary as the command, printing
// its directory and the variables keys, and returns what it printed by
// line ("dir" for the directory).
func execLines(t *testing.T, keys string, args ...string) map[string]string {
	t.Helper()
	t.Setenv(printEnv, keys)
	out := mustRun(t, append(append([]string{"exec"}, args...), "--", os.Args[0])...)
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(out, "\r\n", "\n")), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			got[k] = v
		} else if k, ok := strings.CutSuffix(line, " unset"); ok {
			got[k] = "(unset)"
		}
	}
	return got
}

func TestExecCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("FROM_FILE=file\nBOTH=file\nOURS=file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	saveProjects(t, map[string]*config.Project{
		"api":    {Dir: dir, Cmd: "run", EnvFile: ".env", Env: map[string]string{"BOTH": "env", "ONLY_ENV": "env"}},
		"broken": {Dir: dir, Cmd: "run", EnvFile: "missing.env"},
		"gone":   {Dir: filepath.Join(dir, "gone"), Cmd: "run"},
	})
	t.Setenv("OURS", "runr's")
	t.Setenv("INHERITED", "yes")
	t.Setenv("FORCE_COLOR", "")
	os.Unsetenv("FORCE_COLOR") // restored by t.Setenv's cleanup

	got := execLines(t, "FROM_FILE,BOTH,ONLY_ENV,OURS,INHERITED,FORCE_COLOR", "api")
	want := map[string]string{
		"FROM_FILE": "file", "BOTH": "env", "ONLY_ENV": "env",
		"OURS":      "file", // the env file wins over runr's environment
		"INHERITED": "yes", "FORCE_COLOR": "(unset)",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if !sameDir(t, got["dir"], dir) {
		t.Errorf("dir = %q, want %q", got["dir"], dir)
	}

	// The command's exit code.
	os.Unsetenv(printEnv) // restored by execLines's t.Setenv
	t.Setenv(exitEnv, "3")
	out, _, err := run(t, "exec", "api", "--", os.Args[0])
	if exitCode(err) != 3 || !strings.Contains(out, "child ran") {
		t.Errorf("exit 3: %v, out %q", err, out)
	}
	os.Unsetenv(exitEnv)

	// runr's own errors: 2.
	for _, c := range []struct {
		args []string
		err  string
	}{
		{[]string{"exec", "web", "--", os.Args[0]}, `unknown project "web"`},
		{[]string{"exec", "broken", "--", os.Args[0]}, "broken: reading env file"},
		{[]string{"exec", "gone", "--", os.Args[0]}, "gone: dir " + filepath.Join(dir, "gone") + " does not exist"},
		{[]string{"exec", "api"}, "give the command after --"},
		{[]string{"exec", "api", "web", "--", os.Args[0]}, "give one project before --"},
		{[]string{"exec", "--", os.Args[0]}, "give one project before --"},
		{[]string{"exec", "api", "--worktree", dir, "--", os.Args[0]}, "is not in a git repository"},
	} {
		_, _, err := run(t, c.args...)
		wantErr(t, err, c.err)
		if code := exitCode(err); code != 2 {
			t.Errorf("%v: exit code %d", c.args, code)
		}
	}
	if _, _, err := run(t, "exec", "api", "--", filepath.Join(dir, "no-such-command")); exitCode(err) != 127 {
		t.Errorf("missing command: %v (code %d)", err, exitCode(err))
	}
}

func TestExecRootAndWorktree(t *testing.T) {
	repo, wt := newWorktreeRepo(t)
	saveProjects(t, map[string]*config.Project{
		"api": {Dir: "$RUNR_ROOT/src/api", Cmd: "run", Env: map[string]string{"PORT": "8080"}},
	})
	t.Setenv(config.RootEnvVar, repo)

	got := execLines(t, "PORT", "api")
	if !sameDir(t, got["dir"], filepath.Join(repo, "src", "api")) || got["PORT"] != "8080" {
		t.Errorf("$RUNR_ROOT: %v", got)
	}
	got = execLines(t, "PORT", "api", "--worktree", wt)
	if !sameDir(t, got["dir"], filepath.Join(wt, "src", "api")) || got["PORT"] != "8080" {
		t.Errorf("--worktree: %v", got)
	}
}

// sameDir reports whether a and b are the same directory, symlinks
// resolved (macOS's temporary directories are under one).
func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && samePath(ra, rb)
}
