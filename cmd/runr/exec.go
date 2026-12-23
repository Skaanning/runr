package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/Skaanning/runr/internal/proc"
	"github.com/Skaanning/runr/internal/supervisor"
)

func newExecCmd() *cobra.Command {
	var worktree string
	cmd := &cobra.Command{
		Use:   "exec <name> [--worktree <dir>] -- <command> [args...]",
		Short: "Run a command in a project's directory with its environment",
		Long: "Run a command (no shell) the way runr runs the project's own: in its\n" +
			"directory, with the environment runr gives it (its env_file, then its env, on\n" +
			"top of yours). Tests, migrations and scripts then see the same settings as the\n" +
			"program. No session is needed. runr exits with the command's exit code; with\n" +
			"2 if it couldn't run it (an unknown project, a missing env file).\n\n" +
			"--worktree runs it in the project's directory in that git worktree, as\n" +
			"runr up --worktree does.",
		Example: "  runr exec api -- go test ./...\n" +
			"  runr exec api -- sh -c 'psql \"$DATABASE_URL\" -c \"select 1\"'\n" +
			"  runr exec api --worktree . -- go run ./cmd/migrate up",
		ValidArgsFunction: completeFirstArg(completeProjects),
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			switch {
			case dash < 0 || dash == len(args):
				return withCode(2, errors.New("give the command after --, e.g. runr exec api -- make test"))
			case dash != 1:
				return withCode(2, errors.New("give one project before --"))
			}
			name, command := args[0], args[1:]
			s, err := loadStore()
			if err != nil {
				return withCode(2, err)
			}
			p := s.cfg.Projects[name]
			if p == nil {
				return withCode(2, fmt.Errorf("unknown project %q", name))
			}
			dir := ""
			if worktree != "" {
				dirs, err := worktreeDirs(s.cfg, []string{name}, worktree)
				if err != nil {
					return withCode(2, err)
				}
				dir = dirs[name]
			}
			if dir, err = supervisor.RunDir(p, dir); err != nil {
				return withCode(2, fmt.Errorf("%s: %w", name, err))
			}
			layers, err := supervisor.EnvLayers(p)
			if err != nil {
				return withCode(2, fmt.Errorf("%s: %w", name, err))
			}
			code, err := child{
				args: command,
				dir:  dir,
				// Not proc.DefaultEnv or TERM: those are for programs
				// writing to a pipe, and the command has the terminal.
				env:   proc.BuildEnv(os.Environ(), layers...),
				stdin: cmd.InOrStdin(), stdout: cmd.OutOrStdout(), stderr: cmd.ErrOrStderr(),
			}.run()
			switch {
			case err != nil:
				return withCode(code, err)
			case code != 0:
				return &exitError{code: code}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return withCode(2, err) })
	cmd.Flags().StringVar(&worktree, "worktree", "", "run it in the project's directory in the git worktree <dir> is in")
	return cmd
}
