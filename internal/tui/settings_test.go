package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang/effects"

	"github.com/Skaanning/runr/internal/config"
)

// settingsScreen opens the settings page on a 400x30 launcher, wide enough
// for long temporary directories (macOS, Windows), and returns the rows
// inside its pane.
func settingsScreen(t *testing.T, m *launcherModel) []string {
	t.Helper()
	m.Update(tea.WindowSizeMsg{Width: 400, Height: 30})
	if m.settings == nil {
		m.Update(key("s"))
	}
	rows := launcherScreen(m)
	if !strings.HasPrefix(rows[2], "╭─ settings ─") {
		t.Fatalf("no settings pane:\n%s", strings.Join(rows, "\n"))
	}
	return inFrame(rows[3:21])
}

func TestSettingsPage(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	m.now = testNow
	m.Update(key("s"))
	if m.settings == nil || !m.settings.preview.playing(config.AnimationLogo) {
		t.Fatal("s didn't open the settings with a playing preview")
	}
	rows := settingsScreen(t, m)
	if !strings.HasPrefix(rows[1], "▸ theme       ‹ terminal ›") || !strings.Contains(rows[1], "the terminal's own colors") {
		t.Errorf("theme row = %q", rows[1])
	}
	if !strings.HasPrefix(rows[2], "  animation   ‹ random ›") || !strings.Contains(rows[2], "a different effect each time") {
		t.Errorf("animation row = %q", rows[2])
	}
	if !strings.HasPrefix(rows[3], "  mode        ‹ off ›") {
		t.Errorf("mode row = %q", rows[3])
	}
	if !strings.HasPrefix(rows[5], "  preview") || !strings.Contains(rows[7], "space  play again") {
		t.Errorf("preview rows:\n%s", strings.Join(rows[5:8], "\n"))
	}
	if !strings.HasPrefix(rows[9], "  shutdown    ‹ 5s ›") || !strings.Contains(rows[9], "in the shared config") {
		t.Errorf("shutdown row = %q", rows[9])
	}
	if !strings.HasPrefix(rows[10], "  sidebar     ‹ all projects ›") {
		t.Errorf("sidebar row = %q", rows[10])
	}
	if !strings.HasPrefix(rows[12], "  RUNR_ROOT   not saved, e.g. ~/code") {
		t.Errorf("root row = %q", rows[12])
	}
	if !strings.HasPrefix(rows[16], "  config      ") || !strings.HasPrefix(rows[17], "  personal    ") || !strings.Contains(rows[17], "local.toml") {
		t.Errorf("file rows:\n%s", strings.Join(rows[16:18], "\n"))
	}
	screen := launcherScreen(m)
	if status := screen[28]; !strings.HasPrefix(status, "  SETTINGS  ") {
		t.Errorf("status bar = %q", status)
	}
	if help := screen[29]; !strings.Contains(help, "enter  list") || !strings.Contains(help, "esc  cancel") {
		t.Errorf("help = %q", help)
	}

	// ←→ change the value under the cursor; the preview plays it.
	m.Update(key("down"))
	gen := m.settings.preview.gen
	m.Update(key("right"))
	if m.settings.effect != effects.Names()[0] || m.settings.preview.gen == gen {
		t.Errorf("right: effect %q, preview replayed %v", m.settings.effect, m.settings.preview.gen != gen)
	}
	m.Update(key("left"))
	m.Update(key("left")) // wraps around
	if names := effects.Names(); m.settings.effect != names[len(names)-1] {
		t.Errorf("left twice from the first effect: %q", m.settings.effect)
	}
	m.Update(key("down"))
	m.Update(key("right"))
	if m.settings.mode != config.AnimationLogo {
		t.Errorf("mode = %q", m.settings.mode)
	}

	// enter on the animation row opens the list; picking plays it.
	m.Update(key("up"))
	m.Update(key("enter"))
	if m.picker == nil {
		t.Fatal("enter on the animation row didn't open the list")
	}
	typeInto(m, "matr")
	m.Update(key("enter"))
	if m.picker != nil || m.settings == nil || m.settings.effect != "matrix" {
		t.Fatalf("after picking matrix: picker %v, settings %v", m.picker != nil, m.settings != nil)
	}

	// esc closes without saving.
	m.Update(key("esc"))
	if m.settings != nil || len(saved) > 0 || m.cfg.Local.Animation != "" {
		t.Fatal("esc saved the settings or left them open")
	}

	// ctrl+s saves to the personal settings and plays the intro.
	m.Update(key("s"))
	m.Update(key("down"))
	m.Update(key("down"))
	m.Update(key("right")) // logo
	m.Update(key("up"))
	m.settings.effect = "matrix"
	m.Update(key("ctrl+s"))
	if len(saved) != 1 || saved[0].Animation != "matrix" || saved[0].AnimationMode != "logo" {
		t.Fatalf("saved %+v", saved)
	}
	if m.settings != nil || m.cfg.Animation() != "matrix" || !m.intro.playing(config.AnimationLogo) {
		t.Error("saving didn't close the page and play the intro")
	}
	if !strings.Contains(m.notice, "matrix on the runr mark") {
		t.Errorf("notice = %q", m.notice)
	}

	// The defaults stay out of the file; a failed save keeps the page open.
	m.Update(key("s"))
	m.settings.effect, m.settings.mode = config.AnimationRandom, config.AnimationOff
	fail = errors.New("disk full")
	m.Update(key("ctrl+s"))
	if m.settings == nil || !strings.Contains(m.notice, "disk full") || m.cfg.Animation() != "matrix" {
		t.Fatalf("failed save: page open %v, notice %q", m.settings != nil, m.notice)
	}
	fail = nil
	m.settingsRow(settingsMode)
	m.Update(key("enter")) // on the mode row: save
	if len(saved) != 2 || saved[1].Animation != "" || saved[1].AnimationMode != "" {
		t.Fatalf("saved %+v", saved[1])
	}
	if m.settings != nil || m.intro.player != nil || !strings.Contains(m.notice, "animation off") {
		t.Errorf("saving off: page open %v, playing %v, notice %q", m.settings != nil, m.intro.player != nil, m.notice)
	}
}

func TestSettingsRoot(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	t.Cleanup(func() { config.SetSavedRoot("") })
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.cfg.Projects["api"].Dir = "$RUNR_ROOT/api"
	m.reload()
	if !m.missing["api"] {
		t.Fatal("api's dir counts as there without a root")
	}
	info := func() string {
		rows := settingsScreen(t, m)
		return strings.Join(rows[12:15], "\n")
	}

	got := info()
	if !strings.Contains(got, "not set · 1 project uses it and won't start") {
		t.Errorf("unset:\n%s", got)
	}

	// Typing on the root row edits it; q and space are text there.
	m.Update(key("up")) // wraps around to the last row
	if m.settings.row != settingsRoot || !m.settings.root.Focused() {
		t.Fatal("the root's field isn't focused")
	}
	typeInto(m, "relative q")
	if m.settings == nil || m.settings.root.Value() != "relative q" {
		t.Fatalf("typed: page open %v", m.settings != nil)
	}
	if got := info(); !strings.Contains(got, "is not an absolute path") {
		t.Errorf("relative:\n%s", got)
	}
	m.Update(key("enter"))
	if m.settings == nil || len(saved) != 0 || !strings.Contains(m.notice, "is not an absolute path") {
		t.Fatalf("a relative root was saved: %+v, notice %q", saved, m.notice)
	}

	m.settings.root.SetValue("")
	m.Update(tea.PasteMsg{Content: root})
	if got := info(); !strings.Contains(got, config.DisplayPath(root)+"  ✓ exists · 1 project uses it") || !strings.Contains(got, "your own, in local.toml") {
		t.Errorf("typed root:\n%s", got)
	}
	m.Update(key("enter"))
	if len(saved) != 1 || saved[0].Root != root || m.cfg.Local.Root != root {
		t.Fatalf("saved %+v", saved)
	}
	if got, ok, _ := config.Root(); !ok || got != root || m.missing["api"] {
		t.Errorf("after saving: Root() = %q, %v; api missing %v", got, ok, m.missing["api"])
	}

	// $RUNR_ROOT wins over the saved root.
	env := t.TempDir()
	t.Setenv(config.RootEnvVar, env)
	if got := info(); !strings.Contains(got, "$RUNR_ROOT in the environment wins: "+config.DisplayPath(env)) {
		t.Errorf("with $RUNR_ROOT:\n%s", got)
	}
	t.Setenv(config.RootEnvVar, "relative/dir")
	if got := info(); !strings.Contains(got, "is not an absolute path") {
		t.Errorf("bad $RUNR_ROOT:\n%s", got)
	}
}

func TestSettingsShowAll(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	settingsScreen(t, m)
	m.settingsRow(settingsShowAll)
	m.Update(key("right"))
	if rows := settingsScreen(t, m); !strings.HasPrefix(rows[10], "▸ sidebar     ‹ session only ›") {
		t.Errorf("sidebar row = %q", rows[10])
	}
	m.Update(key("ctrl+s"))
	if len(saved) != 1 || saved[0].ShowAll == nil || *saved[0].ShowAll || m.cfg.ShowAll() {
		t.Fatalf("saved %+v", saved)
	}

	// Back to the default: out of the file.
	m.Update(key("s"))
	m.settingsRow(settingsShowAll)
	m.Update(key("space"))
	m.Update(key("enter"))
	if len(saved) != 2 || saved[1].ShowAll != nil || !m.cfg.ShowAll() {
		t.Fatalf("saved %+v", saved[1])
	}

	// An older config's show_all = false is overridden in local.toml.
	m.cfg.Settings.ShowAllValue = new(false)
	m.Update(key("s"))
	if m.settings.showAll {
		t.Fatal("the config's show_all isn't the page's value")
	}
	m.settingsRow(settingsShowAll)
	m.Update(key("left"))
	m.Update(key("ctrl+s"))
	if len(saved) != 3 || saved[2].ShowAll == nil || !*saved[2].ShowAll || !m.cfg.ShowAll() {
		t.Fatalf("saved %+v", saved[2])
	}
}

func TestSettingsShutdown(t *testing.T) {
	cfg := launcherConfig(t)
	cfg.Settings.ShutdownTimeoutValue = config.Duration{Duration: 7 * time.Second}
	var savedCfg []*config.Config
	var savedLocal []*config.Local
	var fail error
	m := newLauncherModel(cfg, func(c *config.Config) error {
		if fail != nil {
			return fail
		}
		savedCfg = append(savedCfg, c.Clone())
		return nil
	}, newStyles(terminalTheme))
	m.saveLocal = func(l *config.Local) error {
		cp := *l
		savedLocal = append(savedLocal, &cp)
		return nil
	}
	if rows := settingsScreen(t, m); !strings.HasPrefix(rows[9], "  shutdown    ‹ 7s ›") {
		t.Fatalf("shutdown row = %q", rows[9])
	}
	m.Update(key("down"))
	m.Update(key("down"))
	m.Update(key("down"))
	if m.settings.row != settingsShutdown {
		t.Fatalf("row %d", m.settings.row)
	}
	// A value of its own is kept among the steps.
	m.Update(key("left"))
	if m.settings.shutdown != 5*time.Second {
		t.Fatalf("left from 7s: %v", m.settings.shutdown)
	}
	m.Update(key("right"))
	m.Update(key("right"))
	if m.settings.shutdown != 15*time.Second {
		t.Fatalf("right twice from 5s: %v", m.settings.shutdown)
	}
	if rows := settingsScreen(t, m); !strings.HasPrefix(rows[9], "▸ shutdown    ‹ 15s ›") {
		t.Errorf("shutdown row = %q", rows[9])
	}

	// A failed save of the config saves nothing.
	fail = errors.New("read-only")
	m.Update(key("enter"))
	if m.settings == nil || len(savedLocal) != 0 || !strings.Contains(m.notice, "can't save the shutdown timeout: read-only") {
		t.Fatalf("failed save: page open %v, local saves %d, notice %q", m.settings != nil, len(savedLocal), m.notice)
	}
	fail = nil
	m.Update(key("enter"))
	if len(savedCfg) != 1 || savedCfg[0].Settings.ShutdownTimeout() != 15*time.Second || cfg.Settings.ShutdownTimeout() != 15*time.Second {
		t.Fatalf("config saves: %d", len(savedCfg))
	}
	if len(savedLocal) != 1 || m.settings != nil {
		t.Errorf("local saves %d, page open %v", len(savedLocal), m.settings != nil)
	}

	// The default stays out of the file; unchanged, the config isn't saved.
	m.Update(key("s"))
	m.settings.shutdown = config.DefaultShutdownTimeout
	m.Update(key("ctrl+s"))
	if len(savedCfg) != 2 || savedCfg[1].Settings.ShutdownTimeoutValue.Duration != 0 {
		t.Fatalf("saving 5s: %+v", savedCfg[len(savedCfg)-1].Settings)
	}
	m.Update(key("s"))
	m.Update(key("ctrl+s"))
	if len(savedCfg) != 2 {
		t.Error("the config was saved without a change")
	}

	for d, want := range map[time.Duration]string{15 * time.Second: "15s", time.Minute: "1m", 90 * time.Second: "1m30s", 500 * time.Millisecond: "500ms"} {
		if got := formatTimeout(d); got != want {
			t.Errorf("formatTimeout(%v) = %q", d, got)
		}
	}
}

func TestEffectAbout(t *testing.T) {
	for _, name := range config.AnimationNames() {
		if effectAbout[name] == "" {
			t.Errorf("effect %q has no description", name)
		}
	}
	for _, mode := range config.AnimationModes {
		if modeAbout[mode] == "" {
			t.Errorf("mode %q has no description", mode)
		}
	}
}
