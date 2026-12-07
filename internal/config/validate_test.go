package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// validConfig returns a config that passes validation with no warnings.
func validConfig(t *testing.T) *Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New()
	c.Projects["db"] = &Project{Dir: dir, Cmd: "run-db", ReadyLog: `ready to accept`}
	c.Projects["api"] = &Project{Dir: dir, Cmd: "run-api", EnvFile: ".env", Env: map[string]string{"PORT": "8080"}, DependsOn: []string{"db"}, Color: "cyan"}
	c.Projects["auth"] = &Project{Dir: dir, Cmd: "run-auth", DependsOn: []string{"db"}, Color: "#ff8800"}
	c.Groups["backend"] = []string{"db", "api", "auth"}
	return c
}

func TestValidateOK(t *testing.T) {
	warnings, err := validConfig(t).Validate()
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

func TestValidateOneShot(t *testing.T) {
	c := validConfig(t)
	c.Projects["migrate"] = &Project{Dir: c.Projects["db"].Dir, Cmd: "run-migrations", Ready: ReadyExit, DependsOn: []string{"db"}}
	c.Projects["api"].DependsOn = append(c.Projects["api"].DependsOn, "migrate")
	if _, err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if !c.Projects["migrate"].OneShot() || c.Projects["api"].OneShot() {
		t.Error("OneShot: want true for migrate only")
	}
}

func TestValidateReadyPortAndURL(t *testing.T) {
	c := validConfig(t)
	c.Projects["api"].ReadyPort = 8080
	c.Projects["auth"].ReadyURL = "https://localhost:9000/health?deep=1"
	if _, err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := c.Projects["api"].ReadyConditions(); !reflect.DeepEqual(got, []string{"ready_port"}) {
		t.Errorf("api conditions = %v", got)
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(c *Config)
		want   []string // expected Issue strings, in order
	}{
		{
			"missing cmd and dir",
			func(c *Config) { c.Projects["x"] = &Project{} },
			[]string{`project "x": cmd: is required`, `project "x": dir: is required`},
		},
		{
			"invalid project name",
			func(c *Config) { c.Projects["my api"] = &Project{Dir: c.Projects["db"].Dir, Cmd: "x"} },
			[]string{`project "my api": invalid name (use letters, digits, '.', '_' and '-', starting with a letter or digit)`},
		},
		{
			"name clash",
			func(c *Config) { c.Groups["api"] = []string{"db"} },
			[]string{`project "api": a group has the same name; project and group names must be unique`},
		},
		{
			"unknown dependency",
			func(c *Config) { c.Projects["api"].DependsOn = []string{"dbb"} },
			[]string{`project "api": depends_on: unknown project "dbb"`},
		},
		{
			"group as dependency",
			func(c *Config) { c.Projects["api"].DependsOn = []string{"backend"} },
			[]string{`project "api": depends_on: "backend" is a group; only projects can be dependencies`},
		},
		{
			"self dependency",
			func(c *Config) { c.Projects["db"].DependsOn = []string{"db"} },
			[]string{`project "db": depends_on: a project cannot depend on itself`},
		},
		{
			"duplicate dependency",
			func(c *Config) { c.Projects["api"].DependsOn = []string{"db", "db"} },
			[]string{`project "api": depends_on: "db" is listed more than once`},
		},
		{
			"cycle",
			func(c *Config) { c.Projects["db"].DependsOn = []string{"auth"} },
			[]string{`project "db": depends_on: dependency cycle: db → auth → db`},
		},
		{
			"bad regex",
			func(c *Config) { c.Projects["db"].ReadyLog = "ready (" },
			[]string{"project \"db\": ready_log: invalid regex: error parsing regexp: missing closing ): `ready (`"},
		},
		{
			"unknown ready",
			func(c *Config) { c.Projects["api"].Ready = "port" },
			[]string{`project "api": ready: unknown value "port" (the only value is "exit")`},
		},
		{
			"one-shot with ready_log",
			func(c *Config) { c.Projects["db"].Ready = ReadyExit },
			[]string{`project "db": ready: only one readiness condition per project (it already has ready_log)`},
		},
		{
			"two readiness conditions",
			func(c *Config) {
				c.Projects["api"].ReadyPort, c.Projects["api"].ReadyURL = 8080, "http://localhost:8080/health"
			},
			[]string{`project "api": ready_url: only one readiness condition per project (it already has ready_port)`},
		},
		{
			"bad port",
			func(c *Config) { c.Projects["api"].ReadyPort = 70000 },
			[]string{`project "api": ready_port: 70000 is not a port (1-65535)`},
		},
		{
			"negative port",
			func(c *Config) { c.Projects["api"].ReadyPort = -1 },
			[]string{`project "api": ready_port: -1 is not a port (1-65535)`},
		},
		{
			"url without scheme",
			func(c *Config) { c.Projects["api"].ReadyURL = "localhost:8080/health" },
			[]string{`project "api": ready_url: "localhost:8080/health" must start with http:// or https://`},
		},
		{
			"url without host",
			func(c *Config) { c.Projects["api"].ReadyURL = "http:///health" },
			[]string{`project "api": ready_url: "http:///health" has no host`},
		},
		{
			"bad color",
			func(c *Config) { c.Projects["api"].Color = "teal" },
			[]string{`project "api": color: unknown color "teal" (use a name like "cyan", "bright-red", an ANSI number 0-255 or a hex code like "#ff8800")`},
		},
		{
			"bad env key",
			func(c *Config) { c.Projects["api"].Env["A=B"] = "x" },
			[]string{`project "api": env: invalid variable name "A=B"`},
		},
		{
			"unknown group member",
			func(c *Config) { c.Groups["backend"] = append(c.Groups["backend"], "worker") },
			[]string{`group "backend": unknown project "worker"`},
		},
		{
			"nested group",
			func(c *Config) { c.Groups["all"] = []string{"backend"} },
			[]string{`group "all": "backend" is a group; groups can only contain projects`},
		},
		{
			"duplicate group member",
			func(c *Config) { c.Groups["backend"] = []string{"db", "db"} },
			[]string{`group "backend": "db" is listed more than once`},
		},
		{
			"negative settings",
			func(c *Config) {
				c.Settings.ShutdownTimeoutValue.Duration = -time.Second
				c.Settings.ScrollbackLinesValue = -1
			},
			[]string{`settings: shutdown_timeout: must not be negative`, `settings: scrollback_lines: must not be negative`},
		},
		{
			"unknown theme",
			func(c *Config) { c.Settings.ThemeValue = "solarized" },
			[]string{`settings: theme: unknown theme "solarized" (one of terminal, catppuccin, tokyo-night, gruvbox, nord)`},
		},
		{
			"unknown animation",
			func(c *Config) {
				c.Settings.AnimationValue = "sparkle"
				c.Settings.AnimationModeValue = "full"
			},
			[]string{
				`settings: animation: unknown animation "sparkle" (random or an effect name; see the launcher's settings, s)`,
				`settings: animation_mode: unknown mode "full" (one of off, logo, screen)`,
			},
		},
		{
			"bad error_pattern",
			func(c *Config) { c.Settings.ErrorPatternValue = "(error" },
			[]string{"settings: error_pattern: invalid regex: error parsing regexp: missing closing ): `(error`"},
		},
		{
			"log_dir is a file",
			func(c *Config) { c.Settings.LogDirValue = "validate_test.go" }, // relative to the package
			[]string{`settings: log_dir: validate_test.go is not a directory`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validConfig(t)
			tt.mutate(c)
			_, err := c.Validate()

			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("expected *ValidationError, got %v", err)
			}
			var got []string
			for _, i := range verr.Issues {
				got = append(got, i.String())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("issues:\n got  %q\n want %q", got, tt.want)
			}
		})
	}
}

func TestValidateWarnings(t *testing.T) {
	c := validConfig(t)
	missing := filepath.Join(t.TempDir(), "gone")
	c.Projects["api"].EnvFile = "missing.env"
	c.Projects["auth"].Dir = missing
	c.Groups["empty"] = nil

	warnings, err := c.Validate()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range warnings {
		got = append(got, w.String())
	}
	want := []string{
		`project "api": env_file: ` + filepath.Join(c.Projects["api"].Dir, "missing.env") + ` does not exist`,
		`project "auth": dir: ` + missing + ` does not exist`,
		`group "empty": group is empty`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("warnings:\n got  %q\n want %q", got, want)
	}
}

func TestValidationErrorMessage(t *testing.T) {
	one := &ValidationError{Issues: []Issue{{"project", "api", "cmd", "is required"}}}
	if got := one.Error(); got != `invalid config: project "api": cmd: is required` {
		t.Errorf("single: %q", got)
	}

	two := &ValidationError{Issues: []Issue{
		{"project", "api", "cmd", "is required"},
		{"group", "backend", "", `unknown project "x"`},
	}}
	want := "invalid config (2 problems):\n" +
		"  - project \"api\": cmd: is required\n" +
		"  - group \"backend\": unknown project \"x\""
	if got := two.Error(); got != want {
		t.Errorf("multiple:\n%s\nwant\n%s", got, want)
	}
}

func TestFindCycles(t *testing.T) {
	c := New()
	add := func(name string, deps ...string) { c.Projects[name] = &Project{DependsOn: deps} }
	add("a", "b")
	add("b", "c")
	add("c", "a")
	add("d", "d") // self-dependency: reported by Validate, not as a cycle
	add("e", "f")
	add("f", "e")
	add("g", "a") // depends into a cycle but is not part of it

	var got []string
	for _, cycle := range c.findCycles() {
		got = append(got, strings.Join(cycle, ">"))
	}
	want := []string{"a>b>c>a", "e>f>e"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cycles = %v, want %v", got, want)
	}
}

func TestValidColor(t *testing.T) {
	for _, s := range []string{"cyan", "bright-red", "0", "255", "#fff", "#FF8800"} {
		if !ValidColor(s) {
			t.Errorf("ValidColor(%q) = false", s)
		}
	}
	for _, s := range []string{"", "teal", "Cyan", "256", "-1", "#ff88", "ff8800"} {
		if ValidColor(s) {
			t.Errorf("ValidColor(%q) = true", s)
		}
	}
}

func TestColorCode(t *testing.T) {
	tests := map[string]string{
		"black":        "0",
		"cyan":         "6",
		"bright-red":   "9",
		"bright-white": "15",
		"208":          "208",
		"#ff8800":      "#ff8800",
	}
	for in, want := range tests {
		if got := ColorCode(in); got != want {
			t.Errorf("ColorCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExampleConfigIsValid(t *testing.T) {
	c, err := Load(filepath.Join("..", "..", "examples", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Projects) == 0 || len(c.Groups) == 0 {
		t.Fatalf("example has %d projects, %d groups", len(c.Projects), len(c.Groups))
	}
	// Warnings are expected: the example's dirs don't exist here.
	if _, err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Settings.ShutdownTimeout() != 5*time.Second || c.Settings.ScrollbackLines() != 10000 {
		t.Errorf("settings = %+v", c.Settings)
	}
}

func TestValidateRootUnset(t *testing.T) {
	c := validConfig(t)
	root := filepath.Dir(c.Projects["api"].Dir)
	c.Projects["api"].Dir = "$RUNR_ROOT/" + filepath.Base(c.Projects["api"].Dir)

	t.Setenv(RootEnvVar, root)
	if warnings, err := c.Validate(); err != nil || len(warnings) != 0 {
		t.Fatalf("with the root set: %v, %v", warnings, err)
	}

	t.Setenv(RootEnvVar, "")
	warnings, err := c.Validate()
	if err != nil {
		t.Fatalf("an unset root is a warning, not an error: %v", err)
	}
	if len(warnings) != 1 || warnings[0].String() != `project "api": dir: $RUNR_ROOT is not set` {
		t.Errorf("warnings: %v", warnings)
	}
}
