package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// LocalEnvVar names the environment variable that overrides the location of
// the personal settings file, e.g. for tests.
const LocalEnvVar = "RUNR_LOCAL_CONFIG"

// Local are personal settings, kept apart from the config in local.toml so
// a config can be shared: the theme, the launcher's intro animation, whether
// the running view lists the projects not started, and where $RUNR_ROOT
// points when the variable isn't set. Zero values mean
// "use the default"; use the Config methods rather than reading the fields.
type Local struct {
	Theme           string `toml:"theme,omitempty"`
	ThemeBackground *bool  `toml:"theme_background,omitempty"`
	Animation       string `toml:"animation,omitempty"`
	AnimationMode   string `toml:"animation_mode,omitempty"`
	Root            string `toml:"root,omitempty"`
	ShowAll         *bool  `toml:"show_all,omitempty"`
}

// LocalPath returns the personal settings file: $RUNR_LOCAL_CONFIG if set,
// otherwise runr/local.toml under the OS user config directory, also when
// $RUNR_CONFIG points the config elsewhere.
func LocalPath() (string, error) {
	if p := os.Getenv(LocalEnvVar); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locating config directory: %w", err)
	}
	return filepath.Join(dir, "runr", "local.toml"), nil
}

// LoadLocal reads the personal settings at path. A missing file yields
// empty settings.
func LoadLocal(path string) (*Local, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Local{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading personal settings: %w", err)
	}
	l := &Local{}
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(l); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return nil, fmt.Errorf("%s: unknown field\n%s", path, strict.String())
		}
		var decErr *toml.DecodeError
		if errors.As(err, &decErr) {
			row, col := decErr.Position()
			return nil, fmt.Errorf("%s:%d:%d: %s", path, row, col, strings.TrimPrefix(decErr.Error(), "toml: "))
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := l.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return l, nil
}

// SaveLocal writes the personal settings to path atomically.
func SaveLocal(path string, l *Local) error {
	data, err := toml.Marshal(l)
	if err != nil {
		return fmt.Errorf("encoding personal settings: %w", err)
	}
	return writeAtomic(path, data)
}

// Validate reports a value that isn't one runr knows. The root is checked
// where it is used (Root), like $RUNR_ROOT.
func (l Local) Validate() error {
	var errs []error
	if t := l.Theme; t != "" && !slices.Contains(ThemeNames, t) {
		errs = append(errs, fmt.Errorf("theme: unknown theme %q (one of %s)", t, strings.Join(ThemeNames, ", ")))
	}
	if a := l.Animation; a != "" && !slices.Contains(AnimationNames(), a) {
		errs = append(errs, fmt.Errorf("animation: unknown animation %q (random or an effect name; see the launcher's settings, s)", a))
	}
	if m := l.AnimationMode; m != "" && !slices.Contains(AnimationModes, m) {
		errs = append(errs, fmt.Errorf("animation_mode: unknown mode %q (one of %s)", m, strings.Join(AnimationModes, ", ")))
	}
	return errors.Join(errs...)
}

// Theme is the name of the UI's color theme, one of ThemeNames: from
// local.toml, or else from the config, where it used to be.
func (c *Config) Theme() string {
	if c.Local.Theme != "" {
		return c.Local.Theme
	}
	return c.Settings.Theme()
}

// ThemeBackground reports whether the UI paints the theme's background
// instead of letting the terminal's show through (default false): from
// local.toml, or else from the config, where it used to be.
func (c *Config) ThemeBackground() bool {
	if c.Local.ThemeBackground != nil {
		return *c.Local.ThemeBackground
	}
	return c.Settings.ThemeBackground()
}

// ShowAll reports whether the running view's sidebar also lists the
// registered projects that haven't been started (default true): from
// local.toml, or else from the config, where it used to be.
func (c *Config) ShowAll() bool {
	if c.Local.ShowAll != nil {
		return *c.Local.ShowAll
	}
	return c.Settings.ShowAll()
}

// Animation is the effect the launcher's intro plays, one of
// AnimationNames(); "random" picks one each time.
func (c *Config) Animation() string {
	if c.Local.Animation == "" {
		return AnimationRandom
	}
	return c.Local.Animation
}

// AnimationMode is what the launcher's intro animates, one of
// AnimationModes: nothing (off, the default), the wordmark, or the screen.
func (c *Config) AnimationMode() string {
	if c.Local.AnimationMode == "" {
		return AnimationOff
	}
	return c.Local.AnimationMode
}
