package tui

import (
	"image/color"
	"math/rand/v2"
	"time"

	"github.com/vyrx-dev/tarang"
	fx "github.com/vyrx-dev/tarang/effects"

	"github.com/Skaanning/runr/internal/config"
)

// The intro's effects in the theme's colors: the text settles in the
// wordmark's gradient (accent to magenta), and the effects' own colors
// (rain, beams, flames, sparks…) come from the theme's palette.

// introPalette is the theme's palette as tarang colors.
type introPalette struct {
	// final is the wordmark's colors, the accent to magenta, which the text
	// settles in. Each effect lays it out its own way (left to right,
	// top to bottom, from the center…), so it isn't a color per letter.
	final tarang.Gradient

	bright, dim, accent                     tarang.Color // bright: the strongest text color
	red, green, yellow, blue, magenta, cyan tarang.Color
}

// introPalette returns the theme's colors for the intro's effects.
func (s *styles) introPalette() introPalette {
	p := s.pal
	marks := make([]tarang.Color, len(s.wordmark))
	for i, st := range s.wordmark {
		marks[i] = tarangColor(st.GetForeground())
	}
	ip := introPalette{
		final:   tarang.NewGradient(marks...),
		accent:  tarangColor(p.accent),
		red:     tarangColor(p.ansi[ansiRed]),
		green:   tarangColor(p.ansi[ansiGreen]),
		yellow:  tarangColor(p.ansi[ansiYellow]),
		blue:    tarangColor(p.ansi[ansiBlue]),
		magenta: tarangColor(p.ansi[ansiMagenta]),
		cyan:    tarangColor(p.ansi[ansiCyan]),
	}
	switch {
	case p.fg != nil:
		ip.bright = tarangColor(p.fg)
	case s.dark:
		ip.bright = tarangColor(p.ansi[ansiBrightWhite])
	default:
		ip.bright = tarangColor(p.ansi[ansiBlack])
	}
	ip.dim = tarangColor(p.ansi[ansiBrightBlack])
	if p.dim != nil {
		ip.dim = tarangColor(p.dim)
	}
	return ip
}

// tarangColor converts a color; nil (the terminal's default) is unset,
// which tarang draws unstyled.
func tarangColor(c color.Color) tarang.Color {
	if c == nil {
		return tarang.Color{}
	}
	r, g, b, _ := c.RGBA()
	return tarang.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

// introEffect returns the named effect (a random one for "random") in the
// palette's colors, taking d (0: its own timing), or nil for an unknown
// name.
func introEffect(name string, ip introPalette, d time.Duration) tarang.Effect {
	if name == config.AnimationRandom {
		names := fx.Names()
		name = names[rand.IntN(len(names))]
	}
	e, _ := themedEffect(name, ip, d)
	return e
}

// themedEffect builds the named effect in the palette's colors, scaled to
// take d (0: its own timing); ok is false for an effect it doesn't know,
// which then gets tarang's own colors and timing.
func themedEffect(name string, ip introPalette, d time.Duration) (e tarang.Effect, ok bool) {
	g := ip.final
	switch name {
	case "beams":
		return fx.Beams(fx.WithBeamsGradient(g), fx.WithBeamsColor(ip.bright), fx.WithBeamsDuration(d)), true
	case "binarypath":
		return fx.BinaryPath(fx.WithBinaryPathGradient(g), fx.WithBinaryPathBitColor(ip.accent), fx.WithBinaryPathDuration(d)), true
	case "blackhole":
		return fx.Blackhole(fx.WithBlackholeGradient(g), fx.WithBlackholeStarColor(ip.bright), fx.WithBlackholeDuration(d)), true
	case "bouncyballs":
		return fx.BouncyBalls(fx.WithBouncyBallsGradient(g), fx.WithBouncyBallsDuration(d)), true
	case "bubbles":
		return fx.Bubbles(fx.WithBubblesGradient(g), fx.WithBubblesDuration(d)), true
	case "burn":
		return fx.Burn(fx.WithBurnGradient(g), fx.WithBurnFlameGradient(tarang.NewGradient(ip.yellow, ip.red)), fx.WithBurnDuration(d)), true
	case "colorshift":
		return fx.ColorShift(fx.WithColorShiftGradient(g), fx.WithColorShiftDuration(d)), true
	case "crumble":
		return fx.Crumble(fx.WithCrumbleGradient(g), fx.WithCrumbleDuration(d)), true
	case "decrypt":
		return fx.Decrypt(fx.WithDecryptGradient(g), fx.WithDecryptDuration(d)), true
	case "errorcorrect":
		return fx.ErrorCorrect(fx.WithErrorCorrectGradient(g), fx.WithErrorCorrectErrorColor(ip.red), fx.WithErrorCorrectFixedColor(ip.green), fx.WithErrorCorrectDuration(d)), true
	case "expand":
		return fx.Expand(fx.WithExpandGradient(g), fx.WithExpandDuration(d)), true
	case "fireworks":
		return fx.Fireworks(fx.WithFireworksGradient(g), fx.WithFireworksDuration(d)), true
	case "highlight":
		return fx.Highlight(fx.WithHighlightGradient(g), fx.WithHighlightColor(ip.bright), fx.WithHighlightDuration(d)), true
	case "laseretch":
		return fx.LaserEtch(fx.WithLaserEtchGradient(g), fx.WithLaserEtchBeamColor(ip.yellow), fx.WithLaserEtchDuration(d)), true
	case "matrix":
		return fx.Matrix(fx.WithMatrixGradient(g), fx.WithMatrixRainColor(ip.green), fx.WithMatrixHeadColor(ip.bright), fx.WithMatrixDuration(d)), true
	case "middleout":
		return fx.MiddleOut(fx.WithMiddleOutGradient(g), fx.WithMiddleOutDuration(d)), true
	case "orbitingvolley":
		return fx.OrbitingVolley(fx.WithOrbitingVolleyGradient(g), fx.WithOrbitingVolleyLauncherColor(ip.accent), fx.WithOrbitingVolleyDuration(d)), true
	case "overflow":
		return fx.Overflow(fx.WithOverflowGradient(g), fx.WithOverflowDuration(d)), true
	case "pour":
		return fx.Pour(fx.WithPourGradient(g), fx.WithPourDuration(d)), true
	case "print":
		return fx.Print(fx.WithPrintGradient(g), fx.WithPrintDuration(d)), true
	case "rain":
		return fx.Rain(fx.WithRainGradient(g), fx.WithRainDropColor(ip.blue), fx.WithRainDuration(d)), true
	case "randomsequence":
		return fx.RandomSequence(fx.WithRandomSequenceGradient(g), fx.WithRandomSequenceHighlight(ip.bright), fx.WithRandomSequenceDuration(d)), true
	case "rings":
		return fx.Rings(fx.WithRingsGradient(g), fx.WithRingsDuration(d)), true
	case "scattered":
		return fx.Scattered(fx.WithScatteredGradient(g), fx.WithScatteredDuration(d)), true
	case "slice":
		return fx.Slice(fx.WithSliceGradient(g), fx.WithSliceDuration(d)), true
	case "slide":
		return fx.Slide(fx.WithSlideGradient(g), fx.WithSlideDuration(d)), true
	case "smoke":
		return fx.Smoke(fx.WithSmokeGradient(g), fx.WithSmokeColor(ip.dim), fx.WithSmokeDuration(d)), true
	case "spotlights":
		return fx.Spotlights(fx.WithSpotlightsGradient(g), fx.WithSpotlightsDuration(d)), true
	case "spray":
		return fx.Spray(fx.WithSprayGradient(g), fx.WithSprayDuration(d)), true
	case "swarm":
		return fx.Swarm(fx.WithSwarmGradient(g), fx.WithSwarmColor(ip.magenta), fx.WithSwarmDuration(d)), true
	case "sweep":
		return fx.Sweep(fx.WithSweepGradient(g), fx.WithSweepDuration(d)), true
	case "synthgrid":
		return fx.SynthGrid(fx.WithSynthGridGradient(g), fx.WithSynthGridGridColor(ip.magenta), fx.WithSynthGridDuration(d)), true
	case "thunderstorm":
		return fx.Thunderstorm(fx.WithThunderstormGradient(g), fx.WithThunderstormBoltColor(ip.yellow), fx.WithThunderstormRainColor(ip.blue), fx.WithThunderstormDuration(d)), true
	case "typewriter":
		return fx.Typewriter(fx.WithTypewriterGradient(g), fx.WithTypewriterDuration(d)), true
	case "unstable":
		return fx.Unstable(fx.WithUnstableGradient(g), fx.WithUnstableColor(ip.red), fx.WithUnstableDuration(d)), true
	case "vhstape":
		return fx.VHSTape(fx.WithVHSTapeGradient(g), fx.WithVHSTapeGlitchColor(ip.red), fx.WithVHSTapeDuration(d)), true
	case "waves":
		return fx.Waves(fx.WithWavesGradient(g), fx.WithWavesWaveGradient(g), fx.WithWavesDuration(d)), true
	case "wipe":
		return fx.Wipe(fx.WithWipeGradient(g), fx.WithWipeDuration(d)), true
	}
	e, _ = fx.ByName(name)
	return e, false
}
