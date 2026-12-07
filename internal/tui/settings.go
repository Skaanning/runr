package tui

import (
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Skaanning/runr/internal/config"
)

// The settings page (s): the settings that have no other place in the
// launcher. The color theme, previewed on the whole launcher, the intro
// animation's effect and mode, with a preview on the wordmark, whether the running view lists the projects not started, and
// the root $RUNR_ROOT falls back to, from the personal settings
// (local.toml); the shutdown timeout, from the shared config.

// settingsPage is the open settings page. Nothing is saved until ctrl+s.
type settingsPage struct {
	row      int             // the row under the cursor: settingsTheme, …
	theme    string          // one of config.ThemeNames, shown while the page is open
	effect   string          // one of config.AnimationNames()
	mode     string          // one of config.AnimationModes
	shutdown time.Duration   // the config's shutdown_timeout
	showAll  bool            // the running view lists the projects not started
	root     textinput.Model // the saved root, as typed
	preview  intro           // the effect playing on the page's wordmark
}

// The rows of the settings page that can be changed.
const (
	settingsTheme = iota
	settingsEffect
	settingsMode
	settingsShutdown
	settingsShowAll
	settingsRoot
	settingsRows
)

// effectAbout describes tarang's effects in the effect list.
var effectAbout = map[string]string{
	config.AnimationRandom: "a different effect each time",
	"beams":                "beams of light sweep across",
	"binarypath":           "bits travel paths into the letters",
	"blackhole":            "stars fall into a black hole, then burst into the text",
	"bouncyballs":          "balls drop and bounce into place",
	"bubbles":              "letters float in bubbles that pop",
	"burn":                 "the text ignites and cools into place",
	"colorshift":           "a gradient cycles through the letters",
	"crumble":              "the text crumbles to dust and streams back",
	"decrypt":              "random glyphs lock into the letters",
	"errorcorrect":         "swapped letters move back into place",
	"expand":               "letters move out from the center",
	"fireworks":            "shells burst, then the letters drop into place",
	"highlight":            "a bright band sweeps across",
	"laseretch":            "a laser etches the letters, with sparks",
	"matrix":               "digital rain resolves into the text",
	"middleout":            "the middle row first, then outwards",
	"orbitingvolley":       "launchers around the edge fire the letters in",
	"overflow":             "rows scroll past before the real ones settle",
	"pour":                 "letters pour in from the side",
	"print":                "printed row by row, dot-matrix style",
	"rain":                 "drops fall and fade into the letters",
	"randomsequence":       "letters appear in random order",
	"rings":                "letters spin in rings, then settle",
	"scattered":            "letters glide home from random places",
	"slice":                "two halves slide together",
	"slide":                "rows slide in one after another",
	"smoke":                "a smoke front reveals the text",
	"spotlights":           "spotlights roam over the dimmed text",
	"spray":                "letters are sprayed in from an edge",
	"swarm":                "swarms fly the letters in",
	"sweep":                "two sweeps reveal the text",
	"synthgrid":            "a synthwave grid dissolves into the text",
	"thunderstorm":         "rain and lightning, about 12 s",
	"typewriter":           "typed out with a cursor",
	"unstable":             "letters shake, explode and pull back",
	"vhstape":              "tape playback with glitches",
	"waves":                "ripples spread from the center",
	"wipe":                 "a diagonal edge reveals the text",
}

// modeAbout describes the values of animation_mode.
var modeAbout = map[string]string{
	config.AnimationOff:    "no animation",
	config.AnimationLogo:   "the runr mark, when the launcher opens; the list works meanwhile",
	config.AnimationScreen: "the whole launcher, when it opens; any key skips it",
}

// openSettings opens the settings page on the configured values and plays
// the effect on its preview.
func (m *launcherModel) openSettings() tea.Cmd {
	m.intro.stop()
	root := textinput.New()
	root.Prompt = ""
	root.Placeholder = "not saved, e.g. ~/code"
	root.SetValue(m.cfg.Local.Root)
	styles := textinput.DefaultStyles(m.st.dark)
	styles.Cursor.Blink = false
	styles.Cursor.Color = m.st.pal.accent
	for _, s := range []*textinput.StyleState{&styles.Focused, &styles.Blurred} {
		s.Text, s.Placeholder, s.Prompt = m.st.plain, m.st.faint, m.st.plain
	}
	root.SetStyles(styles)
	m.settings = &settingsPage{
		theme: m.cfg.Theme(), effect: m.cfg.Animation(), mode: m.cfg.AnimationMode(),
		shutdown: m.cfg.Settings.ShutdownTimeout(), showAll: m.cfg.ShowAll(), root: root,
	}
	return m.playPreview()
}

// closeSettings closes the settings page without saving, back in the
// configured theme.
func (m *launcherModel) closeSettings() {
	m.settings.preview.stop()
	m.settings = nil
	m.restoreTheme()
}

// playPreview plays the page's effect on its wordmark from the start.
func (m *launcherModel) playPreview() tea.Cmd {
	fx := introEffect(m.settings.effect, m.st.introPalette(), 0)
	return m.settings.preview.start(config.AnimationLogo, fx, wordmarkText, 0, 0, m.now())
}

func (m *launcherModel) updateSettings(msg tea.Msg) tea.Cmd {
	p := m.settings
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		if _, paste := msg.(tea.PasteMsg); paste && p.row == settingsRoot {
			var cmd tea.Cmd
			p.root, cmd = p.root.Update(msg)
			return cmd
		}
		return nil
	}
	m.notice = ""
	switch k.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.closeSettings()
		return nil
	case "up", "shift+tab":
		return m.settingsRow((p.row + settingsRows - 1) % settingsRows)
	case "down", "tab":
		return m.settingsRow((p.row + 1) % settingsRows)
	case "ctrl+s":
		return m.saveSettings()
	case "enter":
		switch p.row {
		case settingsTheme:
			return m.openThemes()
		case settingsEffect:
			return m.openEffects()
		}
		return m.saveSettings()
	}
	if p.row == settingsRoot { // typing
		var cmd tea.Cmd
		p.root, cmd = p.root.Update(msg)
		return cmd
	}
	switch k.String() {
	case "q":
		m.closeSettings()
	case "left", "right":
		step := 1
		if k.String() == "left" {
			step = -1
		}
		switch p.row {
		case settingsTheme:
			p.theme = cycle(config.ThemeNames, p.theme, step)
			m.st.setTheme(themeNamed(p.theme))
			return nil
		case settingsEffect:
			p.effect = cycle(config.AnimationNames(), p.effect, step)
		case settingsMode:
			p.mode = cycle(config.AnimationModes, p.mode, step)
		case settingsShutdown:
			choices := shutdownChoices(p.shutdown)
			i := slices.Index(choices, p.shutdown) + step
			p.shutdown = choices[max(min(i, len(choices)-1), 0)]
			return nil
		case settingsShowAll:
			p.showAll = !p.showAll
			return nil
		}
		return m.playPreview()
	case "space":
		if p.row == settingsShowAll {
			p.showAll = !p.showAll
			return nil
		}
		return m.playPreview()
	}
	return nil
}

// settingsRow moves the cursor to a row; the root's field has the keys
// while it is there.
func (m *launcherModel) settingsRow(row int) tea.Cmd {
	p := m.settings
	p.row = row
	if row == settingsRoot {
		p.root.CursorEnd()
		return p.root.Focus()
	}
	p.root.Blur()
	return nil
}

// shutdownSteps are the shutdown timeouts ←→ go through.
var shutdownSteps = []time.Duration{
	time.Second, 2 * time.Second, 3 * time.Second, 5 * time.Second, 10 * time.Second,
	15 * time.Second, 20 * time.Second, 30 * time.Second, 45 * time.Second,
	time.Minute, 2 * time.Minute,
}

// shutdownChoices returns shutdownSteps with cur among them, in order.
func shutdownChoices(cur time.Duration) []time.Duration {
	if slices.Contains(shutdownSteps, cur) {
		return shutdownSteps
	}
	choices := append(slices.Clone(shutdownSteps), cur)
	slices.Sort(choices)
	return choices
}

// formatTimeout writes a timeout the short way: 15s, 1m, 1m30s, 500ms.
func formatTimeout(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		return strconv.Itoa(int(d/time.Minute)) + "m"
	}
	return d.String()
}

// cycle returns the value step places from v in values, wrapping around.
func cycle(values []string, v string, step int) string {
	i := max(slices.Index(values, v), 0)
	return values[(i+step+len(values))%len(values)]
}

// openEffects opens the list of effects over the settings page; the preview
// plays the one under the cursor once the list is closed.
func (m *launcherModel) openEffects() tea.Cmd {
	p := m.settings
	names := config.AnimationNames()
	items := make([]pickerItem, len(names))
	for i, name := range names {
		items[i] = pickerItem{name: name, label: name, info: effectAbout[name]}
		if name == m.cfg.Animation() {
			items[i].pill = "current"
		}
	}
	pk := &picker{
		title: "animation", action: "use", mode: "settings", noun: "effect", items: items,
		pick: func(it pickerItem) tea.Cmd {
			p.effect = it.name
			return m.playPreview()
		},
	}
	var cmd tea.Cmd
	m.picker, cmd = newPicker(m.st, pk)
	m.picker.cursor = max(slices.Index(names, p.effect), 0)
	return cmd
}

// saveSettings saves the page's values to local.toml, closes it and plays
// the intro as it now is.
func (m *launcherModel) saveSettings() tea.Cmd {
	p := m.settings
	root := strings.TrimSpace(p.root.Value())
	if root != "" {
		if _, err := config.CheckRoot(root); err != nil {
			m.notice = "RUNR_ROOT: " + root + " " + err.Error()
			return m.settingsRow(settingsRoot)
		}
	}
	if p.shutdown != m.cfg.Settings.ShutdownTimeout() {
		c := *m.cfg // save only reads it
		c.Settings.ShutdownTimeoutValue = config.Duration{Duration: p.shutdown}
		if p.shutdown == config.DefaultShutdownTimeout {
			c.Settings.ShutdownTimeoutValue = config.Duration{} // the default stays out of the file
		}
		if m.save != nil {
			if err := m.save(&c); err != nil {
				m.notice = "can't save the shutdown timeout: " + oneLine(err.Error())
				return nil
			}
		}
		m.cfg.Settings.ShutdownTimeoutValue = c.Settings.ShutdownTimeoutValue
	}
	local := m.cfg.Local
	themeChanged := p.theme != m.cfg.Theme()
	if themeChanged {
		local.Theme = p.theme
	}
	local.Animation, local.AnimationMode, local.Root = p.effect, p.mode, root
	local.ShowAll = nil // the config's, or the default, stays out of the file
	if p.showAll != m.cfg.Settings.ShowAll() {
		local.ShowAll = new(p.showAll)
	}
	if local.Animation == config.AnimationRandom {
		local.Animation = "" // the defaults stay out of the file
	}
	if local.AnimationMode == config.AnimationOff {
		local.AnimationMode = ""
	}
	if m.saveLocal != nil {
		if err := m.saveLocal(&local); err != nil {
			m.notice = "can't save the settings: " + oneLine(err.Error())
			return nil
		}
	}
	rootChanged := local.Root != m.cfg.Local.Root
	m.cfg.Local = local
	m.closeSettings()
	themeNote := ""
	if themeChanged {
		themeNote = "theme set to " + p.theme + " · "
		if why := m.dropConfigTheme(); why != "" {
			themeNote += why + " · "
		}
	}
	if rootChanged {
		config.SetSavedRoot(local.Root)
		m.reload() // directories under $RUNR_ROOT moved
		m.gitStale = true
	}
	if p.mode == config.AnimationOff {
		m.notice = themeNote + "settings saved · animation off"
		return nil
	}
	m.notice = themeNote + "animation: " + p.effect + " on the " + map[string]string{config.AnimationLogo: "runr mark", config.AnimationScreen: "whole screen"}[p.mode] + " · a plays it again"
	return m.playIntro()
}

// settingsView renders the page's rows for a width.
func (m *launcherModel) settingsView(width int) []string {
	st, p := m.st, m.settings
	const labelWidth = 12
	valueWidth := 0 // the widest value, so the descriptions line up
	for _, v := range slices.Concat(config.AnimationNames(), config.ThemeNames) {
		valueWidth = max(valueWidth, len(v)+4)
	}
	label := func(s string) string { return st.faint.Render(pad(s, labelWidth)) }
	marker := func(row int) string {
		if p.row == row {
			return st.accent.Render("▸ ")
		}
		return "  "
	}
	value := func(row int, name, v, about string) string {
		val := pad("‹ "+v+" ›", valueWidth)
		if p.row == row {
			val = st.bold.Render(val)
		}
		return marker(row) + label(name) + val + "  " + st.faint.Render(about)
	}
	themeAbout := themeNamed(p.theme).about
	if !st.tints() {
		themeAbout = "this terminal shows 16 colors, so runr uses the terminal theme here"
	}
	rows := []string{
		"",
		value(settingsTheme, "theme", p.theme, themeAbout),
		value(settingsEffect, "animation", p.effect, effectAbout[p.effect]),
		value(settingsMode, "mode", p.mode, modeAbout[p.mode]),
		"",
	}
	var frame []string
	if p.preview.player != nil {
		frame = p.preview.lines(st.profile)
	}
	for i, line := range wordmark {
		head := ""
		if i == 0 {
			head = "preview"
		}
		mark := wordmarkRow(st, line)
		if i < len(frame) {
			mark = frame[i]
		}
		if i == 2 {
			mark += "   " + st.hint("space", "play again")
		}
		rows = append(rows, "  "+label(head)+mark)
	}
	rows = append(rows, "",
		value(settingsShutdown, "shutdown", formatTimeout(p.shutdown), "before a stopping project is killed · in the shared config"),
		value(settingsShowAll, "sidebar", showAllValue[p.showAll], showAllAbout[p.showAll]),
		"",
	)
	p.root.SetWidth(max(width-2-labelWidth-1, 10))
	rows = append(rows, marker(settingsRoot)+label("RUNR_ROOT")+p.root.View())
	for _, r := range m.rootInfo() {
		rows = append(rows, "  "+label("")+r)
	}
	rows = append(rows, "")
	if path, err := config.Path(); err == nil {
		rows = append(rows, "  "+label("config")+config.DisplayPath(path)+st.faint.Render("  (can be shared)"))
	}
	if path, err := config.LocalPath(); err == nil {
		rows = append(rows, "  "+label("personal")+config.DisplayPath(path)+st.faint.Render("  (the settings here but the shutdown)"))
	}
	return rows
}

// rootInfo describes the root: the one in the environment, which wins, or
// the one being typed: where it points and whether that exists, how many
// projects use it, or what it is for.
func (m *launcherModel) rootInfo() []string {
	st := m.st
	using := 0
	for _, p := range m.cfg.Projects {
		if config.RootPrefix(p.Dir) > 0 {
			using++
		}
	}
	uses := strconv.Itoa(using) + " projects use it"
	if using == 1 {
		uses = "1 project uses it"
	}
	where := func(root string) string {
		s := config.DisplayPath(root) + "  "
		if fi, err := os.Stat(root); err == nil && fi.IsDir() {
			s += st.ok.Render("✓") + " " + st.faint.Render("exists")
		} else {
			s += st.warn.Render("does not exist")
		}
		return s + st.faint.Render(" · "+uses)
	}
	env := "export RUNR_ROOT=…"
	if runtime.GOOS == "windows" {
		env = "setx RUNR_ROOT …"
	}

	if config.RootFromEnv() {
		info := st.faint.Render("$RUNR_ROOT in the environment wins: ")
		if root, _, err := config.Root(); err != nil {
			info += st.err.Render(oneLine(err.Error()))
		} else {
			info += where(root)
		}
		return []string{info, st.faint.Render("the root saved here is used where it isn't set")}
	}
	v := strings.TrimSpace(m.settings.root.Value())
	about := st.faint.Render("where you keep your repositories: a shared config writes dirs as $RUNR_ROOT/api")
	if v == "" {
		info := st.warn.Render("not set")
		if using > 0 {
			info += st.faint.Render(" · ") + st.warn.Render(uses+" and won't start")
		}
		return []string{info, about}
	}
	root, err := config.CheckRoot(v)
	if err != nil {
		return []string{st.err.Render(err.Error()), about}
	}
	return []string{where(root), st.faint.Render("your own, in local.toml; " + env + " in the environment wins over it")}
}

// showAllValue names the values of the sidebar row.
var showAllValue = map[bool]string{true: "all projects", false: "session only"}

// showAllAbout describes the values of the sidebar row.
var showAllAbout = map[bool]string{
	true:  "the running view also lists the projects not running, to start them there",
	false: "the running view lists only the session's projects",
}

// settingsHints are the help line's keys while the settings page is open.
func (m *launcherModel) settingsHints() [][2]string {
	switch m.settings.row {
	case settingsTheme:
		return [][2]string{{"↑↓", "move"}, {"←→", "change"}, {"enter", "list"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
	case settingsEffect:
		return [][2]string{{"↑↓", "move"}, {"←→", "change"}, {"enter", "list"}, {"space", "preview"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
	case settingsRoot:
		return [][2]string{{"type", "a directory"}, {"↑↓", "move"}, {"enter", "save"}, {"esc", "cancel"}}
	case settingsShutdown, settingsShowAll:
		return [][2]string{{"↑↓", "move"}, {"←→", "change"}, {"enter", "save"}, {"esc", "cancel"}}
	}
	return [][2]string{{"↑↓", "move"}, {"←→", "change"}, {"enter", "save"}, {"space", "preview"}, {"esc", "cancel"}}
}

// settingsTitle is the page's pane title.
func (m *launcherModel) settingsTitle() string {
	return m.st.heading.Render("settings")
}
