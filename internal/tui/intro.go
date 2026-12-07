package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/vyrx-dev/tarang"

	"github.com/Skaanning/runr/internal/config"
)

// The launcher's intro: a tarang effect played over the wordmark or the
// whole launcher when it opens (the animation and animation_mode settings).

// introEvery is how often a playing intro is advanced and redrawn.
const introEvery = time.Second / 30

// screenIntroDuration is how long the intro over the whole launcher takes.
// Many effects reveal a number of characters per frame, so at their own
// timing a full screen takes up to minutes (swarm: 100 s at 180x50); the
// wordmark keeps their own timing.
const screenIntroDuration = 3 * time.Second

// introTickMsg advances the intro it belongs to; at is when it fired. Ticks
// of an older generation are ignored, so a replay never runs two loops.
type introTickMsg struct {
	owner *intro
	gen   int
	at    time.Time
}

// intro plays one effect until it is done, then draws nothing: the caller
// draws its usual, styled text again.
type intro struct {
	player *tarang.Player // nil: not playing
	mode   string         // config.AnimationLogo or config.AnimationScreen
	gen    int
	last   time.Time // when it was last advanced
}

// playing reports whether the intro is playing in the given mode.
func (in *intro) playing(mode string) bool {
	return in.player != nil && in.mode == mode
}

// start plays fx over text on a width by height grid (non-positive: the
// text's own size), from now.
func (in *intro) start(mode string, fx tarang.Effect, text string, width, height int, now time.Time) tea.Cmd {
	in.stop()
	if fx == nil {
		return nil
	}
	in.player = tarang.New(text, fx, tarang.WithSize(width, height), tarang.WithSeed(uint64(now.UnixNano())))
	in.mode, in.last = mode, now
	if in.player.Done() {
		in.player = nil
		return nil
	}
	return in.tick()
}

// stop ends the intro; its pending tick is ignored.
func (in *intro) stop() {
	in.player = nil
	in.gen++
}

func (in *intro) tick() tea.Cmd {
	owner, gen := in, in.gen
	return tea.Tick(introEvery, func(t time.Time) tea.Msg { return introTickMsg{owner: owner, gen: gen, at: t} })
}

// update advances the intro by the time since the last tick and returns the
// next tick, or nil when the effect is done or the tick isn't the intro's.
func (in *intro) update(msg introTickMsg) tea.Cmd {
	if msg.owner != in || msg.gen != in.gen || in.player == nil {
		return nil
	}
	if dt := msg.at.Sub(in.last); dt > 0 {
		in.player.Advance(dt)
	}
	in.last = msg.at
	if in.player.Done() {
		in.player = nil
		return nil
	}
	return in.tick()
}

// lines returns the current frame, one string per row, in the terminal's
// color profile.
func (in *intro) lines(profile colorprofile.Profile) []string {
	return strings.Split(in.player.Frame().String(tarangProfile(profile)), "\n")
}

// tarangProfile maps the terminal's color profile to tarang's.
func tarangProfile(p colorprofile.Profile) tarang.ColorProfile {
	switch {
	case p >= colorprofile.TrueColor:
		return tarang.ProfileTrueColor
	case p >= colorprofile.ANSI256:
		return tarang.ProfileANSI256
	case p >= colorprofile.ANSI:
		return tarang.ProfileANSI16
	}
	return tarang.ProfileNone
}

// wordmarkText is the wordmark as plain text, the logo intro's target.
var wordmarkText = strings.Join(wordmark[:], "\n")

// playIntro plays the configured intro from the start: over the wordmark
// (when it is shown) or over the whole launcher. Nothing when it is off.
func (m *launcherModel) playIntro() tea.Cmd {
	m.intro.stop()
	if m.width == 0 {
		m.introDue = true // when the size is known
		return nil
	}
	m.introDue = false
	s := m.cfg.Settings
	switch s.AnimationMode() {
	case config.AnimationLogo:
		if m.showWordmark() {
			fx := introEffect(s.Animation(), m.st.introPalette(), 0)
			return m.intro.start(config.AnimationLogo, fx, wordmarkText, 0, 0, m.now())
		}
	case config.AnimationScreen:
		if m.width >= minWidth && m.height >= minHeight {
			fx := introEffect(s.Animation(), m.st.introPalette(), screenIntroDuration)
			return m.intro.start(config.AnimationScreen, fx, ansi.Strip(m.renderLauncher()), m.width, m.height, m.now())
		}
	}
	return nil
}

// resized handles a new terminal size: the intro that waited for it starts,
// and one playing over the screen stops, since the screen changed.
func (m *launcherModel) resized() tea.Cmd {
	if m.introDue {
		return m.playIntro()
	}
	if m.intro.playing(config.AnimationScreen) {
		m.intro.stop()
	}
	return nil
}
