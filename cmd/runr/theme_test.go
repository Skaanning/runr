package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Skaanning/runr/internal/config"
)

func TestTheme(t *testing.T) {
	testEnv(t)
	want := strings.Join([]string{
		"* terminal     the terminal's own colors",
		"  catppuccin   mocha · latte",
		"  tokyo-night  night · day",
		"  gruvbox      dark · light",
		"  nord         dark only",
		"",
	}, "\n")
	if got := mustRun(t, "theme"); got != want {
		t.Fatalf("runr theme:\n%s\nwant:\n%s", got, want)
	}

	if got := mustRun(t, "theme", "nord"); got != "Theme set to nord\n" {
		t.Fatalf("runr theme nord = %q", got)
	}
	if got := loadLocal(t).Theme; got != "nord" {
		t.Fatalf("theme = %q, want nord", got)
	}
	if got := loadConfig(t).Settings.ThemeValue; got != "" {
		t.Fatalf("the theme went into the config: %q", got)
	}
	if got := mustRun(t, "theme"); !strings.Contains(got, "  terminal ") || !strings.Contains(got, "* nord ") {
		t.Fatalf("current theme not marked:\n%s", got)
	}

	_, _, err := run(t, "theme", "solarized")
	wantErr(t, err, `unknown theme "solarized" (one of terminal, catppuccin, tokyo-night, gruvbox, nord)`)
	if got := loadLocal(t).Theme; got != "nord" {
		t.Fatalf("theme = %q after a failed set, want nord", got)
	}

	_, _, err = run(t, "theme", "nord", "gruvbox")
	wantErr(t, err, "accepts at most 1 arg")
}

// loadLocal reads the personal settings runr uses in the test.
func loadLocal(t *testing.T) *config.Local {
	t.Helper()
	path, err := config.LocalPath()
	if err != nil {
		t.Fatal(err)
	}
	l, err := config.LoadLocal(path)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestThemeMovesFromTheConfig(t *testing.T) {
	path := testEnv(t)
	if err := os.WriteFile(path, []byte("[settings]\ntheme = \"gruvbox\"\nscrollback_lines = 500\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := mustRun(t, "theme"); !strings.Contains(got, "* gruvbox ") {
		t.Fatalf("the config's theme isn't current:\n%s", got)
	}
	mustRun(t, "theme", "nord")
	cfg := loadConfig(t)
	if cfg.Settings.ThemeValue != "" || cfg.Settings.ScrollbackLines() != 500 || loadLocal(t).Theme != "nord" {
		t.Fatalf("after runr theme nord: config theme %q, local theme %q", cfg.Settings.ThemeValue, loadLocal(t).Theme)
	}
}

func TestSavedRootIsUsed(t *testing.T) {
	testEnv(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	lp, _ := config.LocalPath()
	if err := config.SaveLocal(lp, &config.Local{Root: root}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { config.SetSavedRoot("") })
	mustRun(t, "add", "api", "--dir", filepath.Join(root, "api"), "--", "go", "run", ".")
	if got := loadConfig(t).Projects["api"].Dir; got != "$RUNR_ROOT/api" {
		t.Fatalf("dir = %q, want it under the saved root", got)
	}
}
