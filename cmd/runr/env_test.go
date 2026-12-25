package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Skaanning/runr/internal/config"
)

// tricky are values the export formats must get through a shell unchanged.
var tricky = map[string]string{
	"SPACES":  "two words",
	"QUOTES":  `it's "quoted"`,
	"DOLLAR":  "$HOME and `date` and $(id)",
	"NEWLINE": "line one\nline two",
	"EMPTY":   "",
}

func envProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	env := "FROM_FILE=file\nBOTH=file\nNEWLINE=\"line one\\nline two\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o644); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"BOTH": "env"}
	for k, v := range tricky {
		if k != "NEWLINE" {
			vars[k] = v
		}
	}
	saveProjects(t, map[string]*config.Project{
		"api":    {Dir: dir, Cmd: "run", EnvFile: ".env", Env: vars},
		"broken": {Dir: dir, Cmd: "run", EnvFile: "missing.env"},
		"plain":  {Dir: dir, Cmd: "run"},
	})
	return dir
}

func TestEnvCommand(t *testing.T) {
	envProject(t)
	t.Setenv("INHERITED", "yes")

	out := mustRun(t, "env", "api")
	want := "BOTH=env\n" +
		"DOLLAR=$HOME and `date` and $(id)\n" +
		"EMPTY=\n" +
		"FROM_FILE=file\n" +
		"NEWLINE=line one\nline two\n" +
		"QUOTES=it's \"quoted\"\n" +
		"SPACES=two words\n"
	if out != want {
		t.Errorf("runr env api:\n%s\nwant\n%s", out, want)
	}

	all := mustRun(t, "env", "api", "--all")
	if !strings.Contains(all, "\nINHERITED=yes\n") || !strings.Contains(all, "\nBOTH=env\n") {
		t.Errorf("--all lacks a variable:\n%s", all)
	}

	out = mustRun(t, "env", "api", "--export")
	if !strings.Contains(out, "export QUOTES='it'\\''s \"quoted\"'\n") || !strings.Contains(out, "export EMPTY=''\n") {
		t.Errorf("--export:\n%s", out)
	}
	out = mustRun(t, "env", "api", "--powershell")
	if !strings.Contains(out, "$env:QUOTES = 'it''s \"quoted\"'\n") {
		t.Errorf("--powershell:\n%s", out)
	}

	// No variables: nothing on stdout, a note on stderr.
	for _, flag := range []string{"", "--export", "--powershell"} {
		args := []string{"env", "plain"}
		if flag != "" {
			args = append(args, flag)
		}
		out, errOut, err := run(t, args...)
		if err != nil || out != "" || errOut != "runr: plain gets no variables from runr: its env_file and env set none\n" {
			t.Errorf("%v: err %v, out %q, stderr %q", args, err, out, errOut)
		}
	}

	for _, c := range []struct {
		args []string
		err  string
	}{
		{[]string{"env", "web"}, `unknown project "web"`},
		{[]string{"env", "broken"}, "broken: reading env file"},
		{[]string{"env", "api", "--export", "--powershell"}, "can't be used together"},
	} {
		_, _, err := run(t, c.args...)
		wantErr(t, err, c.err)
	}
}

// TestEnvExportRoundTrip feeds the export lines to a real shell, which must
// get every value back unchanged.
func TestEnvExportRoundTrip(t *testing.T) {
	envProject(t)
	shells := []struct {
		name, flag string
		args       func(script string) []string
		print      func(key string) string // prints the variable's value and "|"
	}{
		{"sh", "--export",
			func(s string) []string { return []string{"-c", s} },
			func(k string) string { return `printf '%s|' "$` + k + `"` }},
		{"pwsh", "--powershell",
			func(s string) []string { return []string{"-NoProfile", "-Command", s} },
			func(k string) string { return "[Console]::Out.Write($env:" + k + " + '|')" }},
	}
	for _, sh := range shells {
		t.Run(sh.name, func(t *testing.T) {
			path, err := exec.LookPath(sh.name)
			if err != nil || sh.name == "sh" && runtime.GOOS == "windows" {
				t.Skipf("no %s here", sh.name)
			}
			script := mustRun(t, "env", "api", sh.flag)
			var want strings.Builder
			for k, v := range tricky {
				script += sh.print(k) + "\n"
				want.WriteString(v + "|")
			}
			out, err := exec.Command(path, sh.args(script)...).CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s\nscript:\n%s", err, out, script)
			}
			got := strings.ReplaceAll(string(out), "\r\n", "\n")
			if got != want.String() {
				t.Errorf("got %q, want %q", got, want.String())
			}
		})
	}
}
