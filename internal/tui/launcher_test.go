package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Skaanning/runr/internal/config"
)

func launcherConfig(t *testing.T) *config.Config {
	t.Setenv(config.RootEnvVar, "") // dirs are stored as typed
	dir := t.TempDir()
	return &config.Config{
		Projects: map[string]*config.Project{
			"db":  {Dir: dir, Cmd: "go run ."},
			"api": {Dir: dir, Cmd: "go run ./cmd/server", DependsOn: []string{"db"}},
			"web": {Dir: dir + "/gone", Cmd: "npm run dev"},
		},
		Groups: map[string][]string{
			"backend": {"db", "api"},
			"empty":   {},
		},
	}
}

func newTestLauncher(t *testing.T, cfg *config.Config) *launcherModel {
	m := newLauncherModel(cfg, nil, newStyles(terminalTheme))
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 14})
	return m
}

// launcherScreen returns the body rows without styling, trailing spaces trimmed.
func launcherScreen(m *launcherModel) []string {
	rows := strings.Split(ansi.Strip(m.render()), "\n")
	for i, r := range rows {
		rows[i] = strings.TrimRight(r, " ")
	}
	return rows
}

func TestLauncherList(t *testing.T) {
	cfg := launcherConfig(t)
	m := newTestLauncher(t, cfg)
	dir := cfg.Projects["db"].Dir
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 15})
	got := launcherScreen(m)[2:13]
	// Long temporary directories (macOS, Windows) lose directories.
	dirWidth := min(len(dir+"/gone"), maxDirWidth)
	short := func(d string) string { return pad(shortenPath(d, dirWidth), dirWidth) }
	want := []string{
		"   Groups",
		"   ╭─ backend ──────────────────────── 2 ─╮  ╭─ empty ────────────────────────── 0 ─╮",
		"   │ [ ] ● db  ● api                      │  │ [ ] (empty)                          │",
		"   ╰──────────────────────────────────────╯  ╰──────────────────────────────────────╯",
		"",
		"   Projects",
		"   [ ] ● api  " + short(dir) + "  go run ./cmd/server · needs db",
		"   [ ] ● db   " + short(dir) + "  go run .",
		"   [ ] ● web  " + short(dir+"/gone") + "  dir does not exist",
		"",
		"",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(m.render(), m.st.command.Render("go run .")) {
		t.Error("the command isn't in its color")
	}
	if help := launcherScreen(m)[14]; help != "  ↑↓←→  move  space  select  enter  start  n  new  e  edit  g  group  d  delete  R  args  /  jump  s  settings  q  quit" {
		t.Fatalf("help = %q", help)
	}
}

func TestShortenPath(t *testing.T) {
	sep := string(filepath.Separator)
	path := strings.Join([]string{"~", "work", "clients", "acme", "api"}, sep)
	for _, tt := range []struct {
		width int
		want  string
	}{
		{40, path},
		{len(path), path},
		{len(path) - 1, "~/…/clients/acme/api"},
		{16, "~/…/acme/api"},
		{11, "~/…/api"},
		{6, "…/api"},
		{3, "…pi"},
		{0, ""},
	} {
		want := strings.ReplaceAll(tt.want, "/", sep)
		if got := shortenPath(path, tt.width); got != want || ansi.StringWidth(got) > tt.width {
			t.Errorf("width %d: %q, want %q", tt.width, got, want)
		}
	}
	if got := shortenPath("/home/someone/projects/api", 20); got != "/…/projects/api" {
		t.Errorf("absolute: %q", got)
	}
}

func TestLauncherProjectColumns(t *testing.T) {
	m := newTestLauncher(t, launcherConfig(t))
	// The prefix "   [ ] ● " and three gaps take 15 cells, the command 20.
	for _, tt := range []struct {
		width, name, dir, git int
		want                  [3]int
	}{
		{200, 10, 80, 50, [3]int{10, maxDirWidth, maxLauncherGitWidth}}, // capped
		{100, 10, 30, 20, [3]int{10, 30, 20}},                           // fits
		{100, 10, 50, 20, [3]int{10, 35, 20}},                           // the directory shrinks first
		{80, 10, 50, 30, [3]int{10, minDirWidth, 19}},                   // then the branch
		{50, 10, 50, 30, [3]int{10, minDirWidth, minGitWidth}},          // down to their minimums
		{100, 10, 80, 0, [3]int{10, maxDirWidth - 3, 0}},                // no git column, no gap for it
		{60, 30, 10, 5, [3]int{24, 10, 5}},                              // short values never grow
	} {
		m.width = tt.width
		n, d, g := m.projectColumns(tt.name, tt.dir, tt.git)
		if got := [3]int{n, d, g}; got != tt.want {
			t.Errorf("width %d, %d/%d/%d: %v, want %v", tt.width, tt.name, tt.dir, tt.git, got, tt.want)
		}
	}
}

func TestLauncherSelection(t *testing.T) {
	m := newTestLauncher(t, launcherConfig(t))
	m.Update(key("space")) // backend → db, api
	if got := m.selection(); !slices.Equal(got, []string{"backend"}) {
		t.Fatalf("selection = %q", got)
	}
	rows := launcherScreen(m)
	if !strings.Contains(rows[4], "│ [x] ● db  ● api ") || !strings.Contains(rows[8], "[x] ● api") || !strings.Contains(rows[len(rows)-2], "2 selected") {
		t.Fatalf("rows:\n%s", strings.Join(rows, "\n"))
	}

	// Unselecting a member leaves the group partly selected.
	m.Update(key("down")) // api
	m.Update(key("space"))
	if got := m.selection(); !slices.Equal(got, []string{"db"}) {
		t.Fatalf("selection = %q", got)
	}
	if !strings.Contains(launcherScreen(m)[4], "│ [-] ● db") {
		t.Fatalf("row = %q", launcherScreen(m)[4])
	}

	m.Update(key("up"))    // backend
	m.Update(key("right")) // empty
	m.Update(key("space")) // empty group: nothing to select
	m.Update(key("left"))
	m.Update(key("space")) // partly selected group → select all
	if got := m.selection(); !slices.Equal(got, []string{"backend"}) {
		t.Fatalf("selection = %q", got)
	}
	m.Update(key("space")) // fully selected → unselect all
	if got := m.selection(); len(got) != 0 {
		t.Fatalf("selection = %q", got)
	}
}

func TestLauncherEnter(t *testing.T) {
	m := newTestLauncher(t, launcherConfig(t))
	_, cmd := m.Update(key("enter")) // nothing selected: the item under the cursor
	if msg := cmd().(startMsg); !slices.Equal(msg.names, []string{"backend"}) {
		t.Fatalf("names = %q", msg.names)
	}
	for range 3 {
		m.Update(key("down"))
	}
	m.Update(key("space")) // web
	m.Update(key("up"))
	m.Update(key("up"))
	m.Update(key("space")) // api
	_, cmd = m.Update(key("enter"))
	if msg := cmd().(startMsg); !slices.Equal(msg.names, []string{"api", "web"}) {
		t.Fatalf("names = %q", msg.names)
	}
}

// launcherRow returns the first screen row containing s, or "".
func launcherRow(m *launcherModel, s string) string {
	for _, r := range launcherScreen(m) {
		if strings.Contains(r, s) {
			return r
		}
	}
	return ""
}

func TestLauncherJumpLabels(t *testing.T) {
	m := newTestLauncher(t, launcherConfig(t))
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 15})
	if strings.Contains(launcherRow(m, "backend"), "a backend") {
		t.Fatal("letters shown before /")
	}
	m.Update(key("/"))
	if !m.jump {
		t.Fatal("/ did not start jump mode")
	}
	for _, want := range []string{"╭─ a backend ──", "╭─ b empty ──"} {
		if launcherRow(m, want) == "" {
			t.Errorf("no card title %q in:\n%s", want, strings.Join(launcherScreen(m), "\n"))
		}
	}
	// Project rows, found by how they end (the cards name the members too).
	for end, want := range map[string]string{"needs db": " c [ ] ● api", "go run .": " d [ ] ● db", "does not exist": " e [ ] ● web"} {
		got := ""
		for _, r := range launcherScreen(m) {
			if strings.HasSuffix(r, end) {
				got = r
			}
		}
		if !strings.HasPrefix(got, want) {
			t.Errorf("row ending in %q = %q, want prefix %q", end, got, want)
		}
	}
	// The card keeps its width: the letter takes room from the border.
	if got, plain := ansi.StringWidth(launcherRow(m, "a backend")), 3+2*cardWidth+cardGap; got != plain {
		t.Errorf("card row width = %d, want %d", got, plain)
	}
	screen := launcherScreen(m)
	if bar := screen[len(screen)-2]; !strings.Contains(bar, "JUMP") {
		t.Errorf("status bar = %q", bar)
	}
	if help := screen[len(screen)-1]; help != "  letter  start group · select project  enter  start selected  esc  done" {
		t.Errorf("help = %q", help)
	}
	m.Update(key("esc"))
	if m.jump || strings.Contains(launcherRow(m, "backend"), "a backend") {
		t.Error("esc did not leave jump mode")
	}
}

func TestLauncherJumpKeys(t *testing.T) {
	m := newTestLauncher(t, launcherConfig(t))
	m.Update(key("/"))
	_, cmd := m.Update(key("a")) // backend
	if cmd == nil {
		t.Fatal("a group's letter started nothing")
	}
	if msg := cmd().(startMsg); !slices.Equal(msg.names, []string{"backend"}) {
		t.Fatalf("names = %q", msg.names)
	}
	if m.jump {
		t.Error("still in jump mode after starting a group")
	}

	m.Update(key("/"))
	m.Update(key("space")) // ignored in jump mode
	m.Update(key("e"))     // web
	m.Update(key("c"))     // api
	if !m.jump || m.cursor != 2 {
		t.Fatalf("jump = %v, cursor = %d after selecting projects", m.jump, m.cursor)
	}
	if got := m.selection(); !slices.Equal(got, []string{"api", "web"}) {
		t.Fatalf("selection = %q", got)
	}
	m.Update(key("e")) // web again: unselected
	m.Update(key("d")) // db: with api, the whole backend group
	m.Update(key("z")) // no item
	if got := m.selection(); !slices.Equal(got, []string{"backend"}) {
		t.Fatalf("selection = %q", got)
	}
	_, cmd = m.Update(key("enter"))
	if msg := cmd().(startMsg); !slices.Equal(msg.names, []string{"backend"}) {
		t.Fatalf("names = %q", msg.names)
	}
	if m.jump {
		t.Error("still in jump mode after enter")
	}

	m.Update(key("/"))
	if _, cmd := m.Update(key("/")); cmd != nil || m.jump {
		t.Error("a second / did not just leave jump mode")
	}
	m.Update(key("/"))
	if _, cmd := m.Update(key("ctrl+c")); cmd == nil || cmd() != tea.Quit() {
		t.Error("ctrl+c did not quit in jump mode")
	}
}

func TestLauncherJumpBusy(t *testing.T) {
	m := newTestLauncher(t, launcherConfig(t))
	m.gitOps.action = "git pull"
	m.Update(key("/"))
	if _, cmd := m.Update(key("a")); cmd != nil || m.notice != "git pull is still running" {
		t.Errorf("cmd = %v, notice = %q", cmd, m.notice)
	}

	empty := newTestLauncher(t, &config.Config{})
	empty.Update(key("/"))
	if empty.jump {
		t.Error("jump mode without any items")
	}
}

func TestLauncherJumpUppercase(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{Projects: map[string]*config.Project{}}
	for i := range 60 {
		cfg.Projects[fmt.Sprintf("p%02d", i)] = &config.Project{Dir: dir, Cmd: "true"}
	}
	m := newTestLauncher(t, cfg)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 80})
	m.Update(key("/"))
	for name, want := range map[string]string{"p00": " a [ ]", "p25": " z [ ]", "p26": " A [ ]", "p51": " Z [ ]", "p52": "   [ ]"} {
		if got := launcherRow(m, name); !strings.HasPrefix(got, want) {
			t.Errorf("row of %s = %q, want prefix %q", name, got, want)
		}
	}
	m.Update(key("A"))
	if !m.selected["p26"] || m.cursor != 26 {
		t.Errorf("A: selected = %v, cursor = %d", m.selected, m.cursor)
	}
}

func TestLauncherQuit(t *testing.T) {
	for _, k := range []string{"q", "esc", "ctrl+c"} {
		m := newTestLauncher(t, launcherConfig(t))
		if _, cmd := m.Update(key(k)); cmd == nil || cmd() != tea.Quit() {
			t.Errorf("%s did not quit", k)
		}
	}
}

func TestLauncherEmpty(t *testing.T) {
	m := newTestLauncher(t, &config.Config{})
	if got := strings.Join(launcherScreen(m), "\n"); !strings.Contains(got, "runr add <name> --dir <path> -- <command>") {
		t.Fatalf("screen:\n%s", got)
	}
	if _, cmd := m.Update(key("enter")); cmd != nil {
		t.Fatal("enter started something with no projects")
	}
	m.Update(key("space"))
}

func TestLauncherScrolls(t *testing.T) {
	cfg := &config.Config{Projects: map[string]*config.Project{}}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		cfg.Projects[n] = &config.Project{Dir: t.TempDir(), Cmd: "x"}
	}
	m := newLauncherModel(cfg, nil, newStyles(terminalTheme))
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 8}) // 4 body rows
	for range 11 {
		m.Update(key("down"))
	}
	if got := launcherScreen(m)[5]; !strings.HasPrefix(got, " ▸ [ ] ● l") {
		t.Fatalf("last body row = %q", got)
	}
	for range 11 {
		m.Update(key("up"))
	}
	if got := launcherScreen(m)[2]; got != "   Projects" {
		t.Fatalf("first body row = %q", got)
	}
}

func TestAppStartsRunningView(t *testing.T) {
	cfg := launcherConfig(t)
	sess := newFakeSession("db", "api")
	var started [][]string
	fail := true
	app := &appModel{cfg: cfg, launcher: newLauncherModel(cfg, nil, newStyles(terminalTheme)), start: func(names []string, _ map[string]string) (Session, error) {
		started = append(started, names)
		if fail {
			return nil, errors.New("cannot start:\n  project web: dir missing")
		}
		return sess, nil
	}}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 10})

	app.Update(startMsg{names: []string{"web"}})
	if app.running != nil || app.launcher.notice != "cannot start: project web: dir missing" {
		t.Fatalf("running = %v, notice = %q", app.running != nil, app.launcher.notice)
	}

	fail = false
	_, cmd := app.Update(startMsg{names: []string{"backend"}})
	if app.running == nil || cmd == nil {
		t.Fatal("running view not started")
	}
	if got := statusRow(app.running); !strings.HasPrefix(got, "  FOLLOW  backend ") {
		t.Fatalf("status bar = %q (size not passed on?)", got)
	}
	app.Update(key("q")) // keys now go to the running view
	if sess.stopAll != 1 {
		t.Fatal("q did not reach the running view")
	}
	if len(started) != 2 {
		t.Fatalf("started = %q", started)
	}
}

// newThemeLauncher returns a launcher whose saves of the personal settings
// are recorded in saved, or fail with *fail if set. Saves of the config fail.
func newThemeLauncher(t *testing.T, theme string, saved *[]*config.Local, fail *error) *launcherModel {
	cfg := launcherConfig(t)
	cfg.Local.Theme = theme
	m := newLauncherModel(cfg, func(*config.Config) error {
		t.Error("the config was saved")
		return nil
	}, newStyles(themeNamed(cfg.Theme())))
	m.saveLocal = func(l *config.Local) error {
		if *fail != nil {
			return *fail
		}
		cp := *l
		*saved = append(*saved, &cp)
		return nil
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 14})
	return m
}

// openThemeList opens the settings page and, on its theme row, the list of
// themes.
func openThemeList(t *testing.T, m *launcherModel) {
	t.Helper()
	if m.settings == nil {
		m.Update(key("s"))
	}
	m.settingsRow(settingsTheme)
	m.Update(key("enter"))
	if m.picker == nil {
		t.Fatal("enter on the theme row did not open the theme list")
	}
}

func TestLauncherThemePicker(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	m.Update(key("t"))
	if m.picker != nil || m.settings != nil {
		t.Fatal("t still opens something")
	}
	openThemeList(t, m)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 15})
	rows := launcherScreen(m)
	want := []string{
		"›   type to filter" + strings.Repeat(" ", 90) + "5 themes",
		"",
		"▌ terminal     ●●●●●●●  the terminal's own colors" + strings.Repeat(" ", 59) + "current",
		"  catppuccin   ●●●●●●●  mocha · latte",
		"  tokyo-night  ●●●●●●●  night · day",
		"  gruvbox      ●●●●●●●  dark · light",
		"  nord         ●●●●●●●  dark only",
	}
	if got := strings.Join(inFrame(rows[3:10]), "\n"); got != strings.Join(want, "\n") || !strings.HasPrefix(rows[2], "╭─ theme ─") {
		t.Fatalf("picker:\n%s\nwant:\n%s", strings.Join(rows[2:11], "\n"), strings.Join(want, "\n"))
	}
	if status := rows[13]; !strings.HasPrefix(status, "  THEME  ") {
		t.Fatalf("status bar = %q", status)
	}

	// Moving the cursor previews the theme under it.
	m.Update(key("down"))
	if m.st.theme.about != catppuccin.about {
		t.Fatalf("preview = %q, want catppuccin", m.st.theme.about)
	}
	m.Update(key("enter")) // back on the page, in catppuccin, not saved yet
	if m.picker != nil || m.settings == nil || m.settings.theme != "catppuccin" || len(saved) != 0 || m.st.theme.about != catppuccin.about {
		t.Fatalf("picker open %v, page theme %q, saved %d", m.picker != nil, m.settings.theme, len(saved))
	}
	m.Update(key("ctrl+s"))
	if len(saved) != 1 || saved[0].Theme != "catppuccin" {
		t.Fatalf("saved %+v", saved)
	}
	if m.cfg.Theme() != "catppuccin" || m.st.theme.about != catppuccin.about || !strings.HasPrefix(m.notice, "theme set to catppuccin · ") {
		t.Fatalf("theme %q, styles %q, notice %q", m.cfg.Theme(), m.st.theme.about, m.notice)
	}

	// Reopened, the cursor starts on the saved theme.
	openThemeList(t, m)
	if it, _ := m.picker.selected(); it.name != "catppuccin" {
		t.Fatalf("cursor on %q, want catppuccin", it.name)
	}
}

func TestLauncherPickerPaste(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	openThemeList(t, m)
	m.Update(tea.PasteMsg{Content: "nord"})
	if it, ok := m.picker.selected(); !ok || it.name != "nord" || len(m.picker.filtered) != 1 {
		t.Fatalf("after pasting a filter: %d items, on %q", len(m.picker.filtered), it.name)
	}
	if m.st.theme.about != themes["nord"].about {
		t.Error("the theme under the cursor isn't previewed")
	}
}

func TestLauncherThemePickerCancel(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "nord", &saved, &fail)
	openThemeList(t, m)
	if it, _ := m.picker.selected(); it.name != "nord" {
		t.Fatalf("cursor on %q, want nord", it.name)
	}
	// Filtering previews the first match.
	m.Update(key("g"))
	m.Update(key("r"))
	if m.st.theme.about != gruvbox.about {
		t.Fatalf("preview = %q, want gruvbox", m.st.theme.about)
	}
	m.Update(key("esc"))
	if m.picker != nil || len(saved) != 0 || m.cfg.Theme() != "nord" || m.st.theme.about != nord.about {
		t.Fatalf("picker open %v, saved %d, theme %q, styles %q", m.picker != nil, len(saved), m.cfg.Theme(), m.st.theme.about)
	}

	// ←→ on the theme row preview too; esc on the page restores the saved one.
	m.Update(key("left")) // gruvbox
	if m.settings.theme != "gruvbox" || m.st.theme.about != gruvbox.about {
		t.Fatalf("left: page theme %q, styles %q", m.settings.theme, m.st.theme.about)
	}
	m.Update(key("right"))
	m.Update(key("right")) // wraps around to terminal
	if m.settings.theme != "terminal" || m.st.theme.about != terminalTheme.about {
		t.Fatalf("right twice: page theme %q", m.settings.theme)
	}
	m.Update(key("esc"))
	if m.settings != nil || len(saved) != 0 || m.st.theme.about != nord.about {
		t.Fatalf("esc: page open %v, saved %d, styles %q", m.settings != nil, len(saved), m.st.theme.about)
	}
}

func TestLauncherThemePickerSaveFails(t *testing.T) {
	var saved []*config.Local
	fail := errors.New("permission denied")
	m := newThemeLauncher(t, "", &saved, &fail)
	openThemeList(t, m)
	m.Update(key("up")) // stays on terminal
	m.Update(key("down"))
	m.Update(key("down")) // tokyo-night
	m.Update(key("enter"))
	m.Update(key("ctrl+s"))
	if m.cfg.Local.Theme != "" || m.settings == nil {
		t.Fatalf("theme %q, page open %v, want the page kept open, nothing saved", m.cfg.Local.Theme, m.settings != nil)
	}
	if m.notice != "can't save the settings: permission denied" {
		t.Fatalf("notice = %q", m.notice)
	}
	m.Update(key("esc"))
	if m.st.theme.about != terminalTheme.about {
		t.Fatalf("styles %q, want the terminal theme back", m.st.theme.about)
	}
}

func TestLauncherThemePicker16Colors(t *testing.T) {
	var saved []*config.Local
	var fail error
	m := newThemeLauncher(t, "", &saved, &fail)
	m.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	openThemeList(t, m)
	rows := inFrame(launcherScreen(m)[3:11])
	if rows[2] != "this terminal shows 16 colors, so runr uses the terminal theme here" {
		t.Fatalf("note = %q", rows[2])
	}
	if rows[5] != "  catppuccin   mocha · latte" {
		t.Fatalf("row = %q (no swatch on 16 colors)", rows[5])
	}
}

func TestLauncherThemeMovesFromTheConfig(t *testing.T) {
	cfg := launcherConfig(t)
	cfg.Settings.ThemeValue = "gruvbox" // where themes used to be
	var savedCfg []*config.Config
	var savedLocal []*config.Local
	m := newLauncherModel(cfg, func(c *config.Config) error {
		savedCfg = append(savedCfg, c.Clone())
		return nil
	}, settingsStyles(cfg))
	m.saveLocal = func(l *config.Local) error {
		cp := *l
		savedLocal = append(savedLocal, &cp)
		return nil
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 14})
	openThemeList(t, m)
	if it, _ := m.picker.selected(); it.name != "gruvbox" {
		t.Fatalf("cursor on %q, want the config's gruvbox", it.name)
	}
	m.Update(key("down")) // nord
	m.Update(key("enter"))
	m.Update(key("ctrl+s"))
	if len(savedLocal) != 1 || savedLocal[0].Theme != "nord" {
		t.Fatalf("personal settings saved: %+v", savedLocal)
	}
	if len(savedCfg) != 1 || savedCfg[0].Settings.ThemeValue != "" || cfg.Settings.ThemeValue != "" || cfg.Theme() != "nord" {
		t.Fatalf("the config's theme wasn't taken out: %d saves", len(savedCfg))
	}
}

// inFrame returns rows of a framed pane without the frame, trailing spaces
// trimmed.
func inFrame(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		r = strings.TrimSuffix(strings.TrimPrefix(r, "│ "), "│")
		out[i] = strings.TrimRight(r, " ")
	}
	return out
}

func TestLauncherShowsResolvedRootDirs(t *testing.T) {
	cfg := launcherConfig(t)
	root := t.TempDir()
	cfg.Projects["db"].Dir = "$RUNR_ROOT"
	t.Setenv(config.RootEnvVar, root)

	m := newTestLauncher(t, cfg)
	screen := strings.Join(launcherScreen(m), "\n")
	if strings.Contains(screen, "$RUNR_ROOT") {
		t.Errorf("the launcher shows the root token:\n%s", screen)
	}

	// Unset, the dir can't be resolved: shown as written, so it says why.
	t.Setenv(config.RootEnvVar, "")
	m = newTestLauncher(t, cfg)
	if screen := strings.Join(launcherScreen(m), "\n"); !strings.Contains(screen, "$RUNR_ROOT") {
		t.Errorf("unset root not shown:\n%s", screen)
	}
}
