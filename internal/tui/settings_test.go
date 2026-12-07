package tui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang/effects"

	"github.com/Skaanning/runr/internal/config"
)

// settingsScreen opens the settings page on a 120x30 launcher and returns
// the rows inside its pane.
func settingsScreen(t *testing.T, m *launcherModel) []string {
	t.Helper()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	if m.settings == nil {
		m.Update(key("s"))
	}
	rows := launcherScreen(m)
	if !strings.HasPrefix(rows[2], "╭─ settings ─") {
		t.Fatalf("no settings pane:\n%s", strings.Join(rows, "\n"))
	}
	return inFrame(rows[3:18])
}

func TestSettingsPage(t *testing.T) {
	var saved []*config.Config
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	m.now = testNow
	m.Update(key("s"))
	if m.settings == nil || !m.settings.preview.playing(config.AnimationLogo) {
		t.Fatal("s didn't open the settings with a playing preview")
	}
	rows := settingsScreen(t, m)
	if !strings.HasPrefix(rows[1], "▸ animation   ‹ random ›") || !strings.Contains(rows[1], "a different effect each time") {
		t.Errorf("animation row = %q", rows[1])
	}
	if !strings.HasPrefix(rows[2], "  mode        ‹ off ›") {
		t.Errorf("mode row = %q", rows[2])
	}
	if !strings.HasPrefix(rows[4], "  preview") || !strings.Contains(rows[6], "space  play again") {
		t.Errorf("preview rows:\n%s", strings.Join(rows[4:7], "\n"))
	}
	screen := launcherScreen(m)
	if status := screen[28]; !strings.HasPrefix(status, "  SETTINGS  ") {
		t.Errorf("status bar = %q", status)
	}
	if help := screen[29]; !strings.Contains(help, "enter  list") || !strings.Contains(help, "esc  cancel") {
		t.Errorf("help = %q", help)
	}

	// ←→ change the value under the cursor; the preview plays it.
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
	for _, r := range "matr" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.Update(key("enter"))
	if m.picker != nil || m.settings == nil || m.settings.effect != "matrix" {
		t.Fatalf("after picking matrix: picker %v, settings %v", m.picker != nil, m.settings != nil)
	}

	// esc closes without saving.
	m.Update(key("esc"))
	if m.settings != nil || len(saved) > 0 || m.cfg.Settings.AnimationValue != "" {
		t.Fatal("esc saved the settings or left them open")
	}

	// ctrl+s saves and plays the intro.
	m.Update(key("s"))
	m.Update(key("down"))
	m.Update(key("right")) // logo
	m.Update(key("up"))
	m.settings.effect = "matrix"
	m.Update(key("ctrl+s"))
	if len(saved) != 1 || saved[0].Settings.AnimationValue != "matrix" || saved[0].Settings.AnimationModeValue != "logo" {
		t.Fatalf("saved %+v", saved)
	}
	if m.settings != nil || m.cfg.Settings.Animation() != "matrix" || !m.intro.playing(config.AnimationLogo) {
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
	if m.settings == nil || !strings.Contains(m.notice, "disk full") || m.cfg.Settings.Animation() != "matrix" {
		t.Fatalf("failed save: page open %v, notice %q", m.settings != nil, m.notice)
	}
	fail = nil
	m.Update(key("down"))
	m.Update(key("enter")) // on the mode row: save
	if len(saved) != 2 || saved[1].Settings.AnimationValue != "" || saved[1].Settings.AnimationModeValue != "" {
		t.Fatalf("saved %+v", saved[1].Settings)
	}
	if m.settings != nil || m.intro.player != nil || m.notice != "animation off" {
		t.Errorf("saving off: page open %v, playing %v, notice %q", m.settings != nil, m.intro.player != nil, m.notice)
	}
}

func TestSettingsRoot(t *testing.T) {
	cfg := launcherConfig(t)
	root := t.TempDir()
	cfg.Projects["api"].Dir = "$RUNR_ROOT/api"
	m := newCardsLauncher(t, cfg, 120, 30)
	rootRows := func() string {
		rows := settingsScreen(t, m)
		return rows[8] + "\n" + rows[9]
	}

	t.Setenv(config.RootEnvVar, root)
	if got := rootRows(); !strings.Contains(got, "RUNR_ROOT   "+config.DisplayPath(root)+"  ✓ exists · 1 project uses it") ||
		!strings.Contains(got, "from the environment") {
		t.Errorf("set:\n%s", got)
	}

	t.Setenv(config.RootEnvVar, filepath.Join(root, "gone"))
	if got := rootRows(); !strings.Contains(got, "does not exist") {
		t.Errorf("missing:\n%s", got)
	}

	t.Setenv(config.RootEnvVar, "")
	if got := rootRows(); !strings.Contains(got, "not set · 1 project uses it and won't start") || !strings.Contains(got, "RUNR_ROOT=") {
		t.Errorf("unset:\n%s", got)
	}

	t.Setenv(config.RootEnvVar, "relative/dir")
	if got := rootRows(); !strings.Contains(got, "is not an absolute path") {
		t.Errorf("bad:\n%s", got)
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
