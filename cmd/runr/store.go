package main

import (
	"fmt"
	"io"

	"github.com/Skaanning/runr/internal/config"
)

// store is the loaded config plus the path it came from, with the personal
// settings from local.toml in cfg.Local.
type store struct {
	path      string
	localPath string
	cfg       *config.Config
}

// loadStore loads the config and the personal settings, and makes the root
// saved there the one $RUNR_ROOT falls back to.
func loadStore() (*store, error) {
	path, err := config.Path()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	localPath, err := config.LocalPath()
	if err != nil {
		return nil, err
	}
	local, err := config.LoadLocal(localPath)
	if err != nil {
		return nil, err
	}
	cfg.Local = *local
	config.SetSavedRoot(local.Root)
	return &store{path: path, localPath: localPath, cfg: cfg}, nil
}

// saveLocal validates the personal settings in cfg.Local and writes them.
func (s *store) saveLocal() error {
	if err := s.cfg.Local.Validate(); err != nil {
		return err
	}
	return config.SaveLocal(s.localPath, &s.cfg.Local)
}

// save validates the config and writes it. Nothing is written if validation
// fails. The returned warnings are non-fatal problems in the whole config.
func (s *store) save() ([]config.Issue, error) {
	warnings, err := s.cfg.Validate()
	if err != nil {
		return nil, err
	}
	return warnings, config.Save(s.path, s.cfg)
}

// printWarnings writes the warnings that concern the given project or group
// (all warnings if name is empty).
func printWarnings(w io.Writer, warnings []config.Issue, name string) {
	for _, issue := range warnings {
		if name == "" || issue.Name == name {
			fmt.Fprintf(w, "warning: %s\n", issue)
		}
	}
}
