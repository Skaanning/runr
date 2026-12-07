package tui

import (
	"os"
	"runtime"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/Skaanning/runr/internal/config"
)

// The settings page (s): the intro animation's effect and mode, with a
// preview on the wordmark, and where $RUNR_ROOT points (read-only: it is an
// environment variable).

// settingsPage is the open settings page. Nothing is saved until ctrl+s.
type settingsPage struct {
	row     int    // the row under the cursor: settingsEffect or settingsMode
	effect  string // one of config.AnimationNames()
	mode    string // one of config.AnimationModes
	preview intro  // the effect playing on the page's wordmark
}

// The rows of the settings page that can be changed.
const (
	settingsEffect = iota
	settingsMode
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
	s := m.cfg.Settings
	m.settings = &settingsPage{effect: s.Animation(), mode: s.AnimationMode()}
	return m.playPreview()
}

// closeSettings closes the settings page without saving.
func (m *launcherModel) closeSettings() {
	m.settings.preview.stop()
	m.settings = nil
}

// playPreview plays the page's effect on its wordmark from the start.
func (m *launcherModel) playPreview() tea.Cmd {
	fx := introEffect(m.settings.effect, m.st.introPalette(), 0)
	return m.settings.preview.start(config.AnimationLogo, fx, wordmarkText, 0, 0, m.now())
}

func (m *launcherModel) updateSettings(msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	m.notice = ""
	p := m.settings
	switch k.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc", "q":
		m.closeSettings()
	case "up", "shift+tab":
		p.row = (p.row + settingsRows - 1) % settingsRows
	case "down", "tab":
		p.row = (p.row + 1) % settingsRows
	case "left", "right":
		step := 1
		if k.String() == "left" {
			step = -1
		}
		if p.row == settingsEffect {
			p.effect = cycle(config.AnimationNames(), p.effect, step)
		} else {
			p.mode = cycle(config.AnimationModes, p.mode, step)
		}
		return m.playPreview()
	case "space":
		return m.playPreview()
	case "enter":
		if p.row == settingsEffect {
			return m.openEffects()
		}
		return m.saveSettings()
	case "ctrl+s":
		return m.saveSettings()
	}
	return nil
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
		if name == m.cfg.Settings.Animation() {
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

// saveSettings saves the page's values, closes it and plays the intro as
// it now is.
func (m *launcherModel) saveSettings() tea.Cmd {
	p := m.settings
	effect, mode := p.effect, p.mode
	if effect == config.AnimationRandom {
		effect = "" // the defaults stay out of the file
	}
	if mode == config.AnimationOff {
		mode = ""
	}
	c := *m.cfg // save only reads it
	c.Settings.AnimationValue, c.Settings.AnimationModeValue = effect, mode
	if m.save != nil {
		if err := m.save(&c); err != nil {
			m.notice = "can't save the settings: " + oneLine(err.Error())
			return nil
		}
	}
	m.cfg.Settings.AnimationValue, m.cfg.Settings.AnimationModeValue = effect, mode
	m.closeSettings()
	if p.mode == config.AnimationOff {
		m.notice = "animation off"
		return nil
	}
	m.notice = "animation: " + p.effect + " on the " + map[string]string{config.AnimationLogo: "runr mark", config.AnimationScreen: "whole screen"}[p.mode] + " · a plays it again"
	return m.playIntro()
}

// settingsView renders the page's rows for a width.
func (m *launcherModel) settingsView(width int) []string {
	st, p := m.st, m.settings
	const labelWidth = 12
	valueWidth := 0 // the widest value, so the descriptions line up
	for _, v := range config.AnimationNames() {
		valueWidth = max(valueWidth, len(v)+4)
	}
	label := func(s string) string { return st.faint.Render(pad(s, labelWidth)) }
	value := func(row int, v, about string) string {
		marker, val := "  ", pad("‹ "+v+" ›", valueWidth)
		if p.row == row {
			marker, val = st.accent.Render("▸ "), st.bold.Render(val)
		}
		return marker + label(rowName(row)) + val + "  " + st.faint.Render(about)
	}
	rows := []string{
		"",
		value(settingsEffect, p.effect, effectAbout[p.effect]),
		value(settingsMode, p.mode, modeAbout[p.mode]),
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
	rows = append(rows, "")
	return append(rows, m.rootRows(label)...)
}

func rowName(row int) string {
	if row == settingsEffect {
		return "animation"
	}
	return "mode"
}

// rootRows describe $RUNR_ROOT: where it points and whether that exists, or
// how to set it, and how many projects use it.
func (m *launcherModel) rootRows(label func(string) string) []string {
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
	howTo := "set it in your shell profile: export RUNR_ROOT=~/code"
	if runtime.GOOS == "windows" {
		howTo = `set it with setx RUNR_ROOT C:\code, then open a new terminal`
	}

	var first, second string
	root, set, err := config.Root()
	switch {
	case err != nil:
		first = st.err.Render(oneLine(err.Error()))
		second = st.faint.Render("change it in your environment; " + howTo)
	case !set:
		first = st.warn.Render("not set")
		if using > 0 {
			first += st.faint.Render(" · ") + st.warn.Render(uses+" and won't start")
		} else {
			first += st.faint.Render(" · lets a shared config write dirs as $RUNR_ROOT/api")
		}
		second = st.faint.Render(howTo)
	default:
		first = config.DisplayPath(root) + "  "
		if fi, err := os.Stat(root); err == nil && fi.IsDir() {
			first += st.ok.Render("✓") + " " + st.faint.Render("exists")
		} else {
			first += st.warn.Render("does not exist")
		}
		first += st.faint.Render(" · " + uses)
		second = st.faint.Render("from the environment; change it where it is set, e.g. your shell profile")
	}
	rows := []string{
		"  " + label("RUNR_ROOT") + first,
		"  " + label("") + second,
	}
	if path, err := config.Path(); err == nil {
		rows = append(rows, "", "  "+label("config")+config.DisplayPath(path))
	}
	return rows
}

// settingsHints are the help line's keys while the settings page is open.
func (m *launcherModel) settingsHints() [][2]string {
	enter := "save"
	if m.settings.row == settingsEffect {
		enter = "list"
	}
	return [][2]string{{"↑↓", "move"}, {"←→", "change"}, {"enter", enter}, {"space", "preview"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
}

// settingsTitle is the page's pane title.
func (m *launcherModel) settingsTitle() string {
	return m.st.heading.Render("settings")
}
