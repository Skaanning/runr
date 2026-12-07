package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/vyrx-dev/tarang"
	"github.com/vyrx-dev/tarang/effects"

	"github.com/Skaanning/runr/internal/config"
)

// introLauncher is a launcher of width by height with the given animation
// settings and the fixed test clock.
func introLauncher(t *testing.T, mode, effect string, width, height int) *launcherModel {
	cfg := launcherConfig(t)
	cfg.Settings.AnimationModeValue, cfg.Settings.AnimationValue = mode, effect
	m := newCardsLauncher(t, cfg, width, height)
	m.now = testNow
	return m
}

// finishIntro ticks the intro until it is done, failing if it never is.
func finishIntro(t *testing.T, m *launcherModel) {
	t.Helper()
	at := testNow()
	for range 2000 { // 200 s of 100 ms steps; the longest effects take ~15 s
		if m.intro.player == nil {
			return
		}
		at = at.Add(100 * time.Millisecond)
		m.Update(introTickMsg{owner: &m.intro, gen: m.intro.gen, at: at})
	}
	t.Fatal("the intro never finished")
}

func TestIntroOff(t *testing.T) {
	m := introLauncher(t, "", "", 200, 20)
	if cmd := m.playIntro(); cmd != nil || m.intro.player != nil {
		t.Fatal("the intro played while off")
	}
	m.Update(key("a"))
	if !strings.Contains(m.notice, "s opens the settings") {
		t.Errorf("a while off: notice %q", m.notice)
	}
	if strings.Contains(ansi.Strip(m.help()), "animate") {
		t.Error("the help shows a while the animation is off")
	}
}

func TestIntroLogo(t *testing.T) {
	m := introLauncher(t, config.AnimationLogo, "typewriter", 96, 20)
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 20}) // room for every hint
	if !strings.Contains(ansi.Strip(m.help()), "a  animate") {
		t.Error("no a hint")
	}
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 20})
	want := launcherScreen(m)[:6]

	m.Update(key("a"))
	if !m.intro.playing(config.AnimationLogo) {
		t.Fatal("a didn't play the logo intro")
	}
	rows := launcherScreen(m)
	if rows[1] == want[1] {
		t.Error("the wordmark is drawn as usual at the start of a typewriter intro")
	}
	if !strings.HasSuffix(rows[2], "   3 projects · 2 groups") || rows[5] != "   Groups" {
		t.Errorf("the rest of the launcher moved:\n%s", strings.Join(rows[:6], "\n"))
	}

	// Keys work as usual meanwhile.
	m.Update(key("down"))
	if m.cursor == 0 || m.intro.player == nil {
		t.Errorf("down during the logo intro: cursor %d, playing %v", m.cursor, m.intro.player != nil)
	}

	m.cursor = 0
	finishIntro(t, m)
	if got := launcherScreen(m)[:6]; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("after the intro:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// No wordmark, no logo intro.
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 19})
	if m.playIntro(); m.intro.player != nil {
		t.Error("the logo intro played without the wordmark")
	}
}

func TestIntroScreen(t *testing.T) {
	m := introLauncher(t, config.AnimationScreen, "decrypt", 96, 20)
	before := strings.Join(launcherScreen(m), "\n")
	if cmd := m.playIntro(); cmd == nil || !m.intro.playing(config.AnimationScreen) {
		t.Fatal("the screen intro didn't play")
	}
	rows := strings.Split(m.render(), "\n")
	if len(rows) != 20 {
		t.Fatalf("%d rows, want 20", len(rows))
	}
	for i, r := range rows {
		if w := ansi.StringWidth(r); w != 96 {
			t.Fatalf("row %d is %d wide, want 96", i, w)
		}
	}

	finishIntro(t, m)
	if got := strings.Join(launcherScreen(m), "\n"); got != before {
		t.Errorf("after the intro:\n%s\nwant:\n%s", got, before)
	}

	// A key skips it and does nothing else.
	m.playIntro()
	m.Update(key("down"))
	if m.intro.player != nil || m.cursor != 0 {
		t.Errorf("a key during the screen intro: playing %v, cursor %d", m.intro.player != nil, m.cursor)
	}

	// So does a resize.
	m.playIntro()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	if m.intro.player != nil {
		t.Error("the screen intro went on after a resize")
	}
}

func TestIntroStaleTicks(t *testing.T) {
	m := introLauncher(t, config.AnimationLogo, "decrypt", 96, 20)
	m.playIntro()
	old := introTickMsg{owner: &m.intro, gen: m.intro.gen, at: testNow().Add(time.Second)}
	m.playIntro() // a replay
	if _, cmd := m.Update(old); cmd != nil {
		t.Error("a tick of the replaced intro scheduled another")
	}
	other := &intro{}
	if cmd := m.intro.update(introTickMsg{owner: other, gen: m.intro.gen}); cmd != nil {
		t.Error("another intro's tick advanced this one")
	}
	if _, cmd := m.Update(introTickMsg{owner: &m.intro, gen: m.intro.gen, at: testNow().Add(introEvery)}); cmd == nil {
		t.Error("the current tick didn't schedule the next")
	}
}

func TestIntroWaitsForSize(t *testing.T) {
	cfg := launcherConfig(t)
	cfg.Settings.AnimationModeValue = config.AnimationLogo
	m := newLauncherModel(cfg, nil, newStyles(terminalTheme))
	m.Init()
	if m.intro.player != nil || !m.introDue {
		t.Fatal("the intro didn't wait for the size")
	}
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 20})
	if !m.intro.playing(config.AnimationLogo) || m.introDue {
		t.Error("the intro didn't play once the size was known")
	}
}

func TestIntroEffect(t *testing.T) {
	ip := newStyles(terminalTheme).introPalette()
	if introEffect("random", ip, 0) == nil || introEffect("matrix", ip, 0) == nil {
		t.Error("random or matrix has no effect")
	}
	if introEffect("sparkle", ip, 0) != nil {
		t.Error("an unknown effect played")
	}
	for p, want := range map[colorprofile.Profile]tarang.ColorProfile{
		colorprofile.TrueColor: tarang.ProfileTrueColor,
		colorprofile.ANSI256:   tarang.ProfileANSI256,
		colorprofile.ANSI:      tarang.ProfileANSI16,
		colorprofile.Ascii:     tarang.ProfileNone,
		colorprofile.NoTTY:     tarang.ProfileNone,
	} {
		if got := tarangProfile(p); got != want {
			t.Errorf("tarangProfile(%v) = %v, want %v", p, got, want)
		}
	}
}

func TestIntroThemeColors(t *testing.T) {
	for _, name := range effects.Names() {
		if _, ok := themedEffect(name, introPalette{}, 0); !ok {
			t.Errorf("effect %q isn't in the theme's colors", name)
		}
	}

	// The text settles in the wordmark's colors, the rest is the theme's.
	st := newStyles(catppuccin)
	ip := st.introPalette()
	for i, c := range ip.final.Stops {
		if want := tarangColor(st.wordmark[i].GetForeground()); c != want {
			t.Errorf("final stop %d = %v, want %v", i, c, want)
		}
	}
	if ip.green != tarangColor(catppuccin.dark.ansi[ansiGreen]) || ip.bright != tarangColor(catppuccin.dark.fg) || ip.dim != tarangColor(catppuccin.dark.dim) {
		t.Errorf("palette = %+v", ip)
	}
	p := tarang.New(wordmarkText, introEffect("decrypt", ip, 0))
	for range 2000 {
		if p.Advance(100 * time.Millisecond); p.Done() {
			break
		}
	}
	stops := map[tarang.Color]bool{}
	for _, c := range ip.final.Stops {
		stops[c] = true
	}
	if c := p.Frame().At(0, 0).Style.FG; !stops[c] {
		t.Errorf("decrypt's top-left letter settled in %v, not a wordmark color", c)
	}

	// The terminal theme leaves fg to the terminal: bright is bright white
	// on dark terminals.
	if got := newStyles(terminalTheme).introPalette().bright; got != tarangColor(terminalANSI[ansiBrightWhite]) {
		t.Errorf("bright on a dark terminal = %v", got)
	}
	if c := tarangColor(nil); c.Set {
		t.Errorf("tarangColor(nil) = %v", c)
	}
}

func TestIntroScreenDuration(t *testing.T) {
	// Every effect takes about screenIntroDuration over a big screen.
	m := introLauncher(t, config.AnimationScreen, "decrypt", 180, 50)
	text := ansi.Strip(m.renderLauncher())
	for _, name := range effects.Names() {
		p := tarang.New(text, introEffect(name, m.st.introPalette(), screenIntroDuration), tarang.WithSize(180, 50))
		for !p.Done() && p.Elapsed() < 2*screenIntroDuration {
			p.Advance(introEvery)
		}
		if el := p.Elapsed(); !p.Done() || el < screenIntroDuration/2 || el > screenIntroDuration+time.Second/2 {
			t.Errorf("%s took %v (done %v), want about %v", name, el, p.Done(), screenIntroDuration)
		}
	}
}
