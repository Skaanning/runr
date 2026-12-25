package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Skaanning/runr/internal/proc"
	"github.com/Skaanning/runr/internal/supervisor"
)

func newEnvCmd() *cobra.Command {
	var all, export, powershell bool
	cmd := &cobra.Command{
		Use:   "env <name>",
		Short: "Print the environment variables runr gives a project",
		Long: "Print the variables runr adds for a project on top of its own environment\n" +
			"(its env_file, then its env) as sorted KEY=VALUE lines; --all prints the whole\n" +
			"environment runr exec would give a command. --export prints them as\n" +
			"export KEY='value' lines for a POSIX shell (Git Bash too), --powershell as\n" +
			"$env:KEY = 'value' lines:\n\n" +
			"  eval \"$(runr env api --export)\"\n" +
			"  runr env api --powershell | Invoke-Expression\n\n" +
			"Env files often hold secrets: to use them without printing them, run the\n" +
			"command with runr exec instead.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeFirstArg(completeProjects),
		RunE: func(cmd *cobra.Command, args []string) error {
			if export && powershell {
				return errors.New("--export and --powershell can't be used together")
			}
			name := args[0]
			s, err := loadStore()
			if err != nil {
				return err
			}
			p := s.cfg.Projects[name]
			if p == nil {
				return fmt.Errorf("unknown project %q", name)
			}
			layers, err := supervisor.EnvLayers(p)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			var base []string
			if all {
				base = os.Environ()
			}
			vars := proc.BuildEnv(base, layers...)
			if len(vars) == 0 {
				// Without this an empty output looks like a failure that
				// printed nothing; stdout stays empty for eval.
				fmt.Fprintf(cmd.ErrOrStderr(), "runr: %s gets no variables from runr: its env_file and env set none\n", name)
				return nil
			}
			slices.Sort(vars)
			format := plainVar
			switch {
			case export:
				format = posixVar
			case powershell:
				format = powershellVar
			}
			return printVars(cmd.OutOrStdout(), vars, format)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "the whole environment, yours included")
	cmd.Flags().BoolVar(&export, "export", false, "print export KEY='value' lines for a POSIX shell")
	cmd.Flags().BoolVar(&powershell, "powershell", false, "print $env:KEY = 'value' lines for PowerShell")
	return cmd
}

// printVars writes each KEY=VALUE pair of vars in format.
func printVars(w io.Writer, vars []string, format func(key, value string) string) error {
	bw := &strings.Builder{}
	for _, kv := range vars {
		// Windows has entries like "=C:=C:\dir" whose key starts with '='.
		i := strings.IndexByte(kv[1:], '=') + 1
		if i == 0 {
			continue
		}
		if format != nil {
			bw.WriteString(format(kv[:i], kv[i+1:]))
		}
		bw.WriteByte('\n')
	}
	_, err := io.WriteString(w, bw.String())
	return err
}

// plainVar is KEY=VALUE, as env prints it.
func plainVar(key, value string) string { return key + "=" + value }

// posixVar is an export line for sh, bash, zsh and the like: the value in
// single quotes, which keep everything (newlines too) but a single quote.
func posixVar(key, value string) string {
	return "export " + key + "='" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// powershellVar sets the variable in PowerShell: in a single-quoted string
// only a single quote is special, written twice. A key with characters
// outside letters, digits and _ needs ${env:…}.
func powershellVar(key, value string) string {
	ref := "$env:" + key
	if strings.ContainsFunc(key, func(r rune) bool {
		return r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}) {
		ref = "${env:" + strings.ReplaceAll(key, "}", "`}") + "}"
	}
	return ref + " = '" + strings.ReplaceAll(value, "'", "''") + "'"
}
