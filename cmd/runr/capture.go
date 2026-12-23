package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Skaanning/runr/internal/control"
	"github.com/Skaanning/runr/internal/logfile"
	"github.com/Skaanning/runr/internal/plaintext"
)

// errInterrupted ends runr capture's --until wait on Ctrl+C.
var errInterrupted = errors.New("interrupted")

func newCaptureCmd() *cobra.Command {
	var lines, pid int
	var errorsOnly bool
	var until string
	var settle, timeout time.Duration
	cmd := &cobra.Command{
		Use:   "capture [name...] -- <command> [args...]",
		Short: "Run a command, then print what the session's projects logged meanwhile",
		Long: "Run a command (no shell; its output shows as usual), then print the lines the\n" +
			"given projects and groups (or all of a running session's projects) logged\n" +
			"while it ran, in the format of runr logs. runr exits with the command's exit\n" +
			"code; with 2 if it couldn't run it (no session, an unknown name).\n\n" +
			"After the command exits, runr waits --settle for lines that come late. For a\n" +
			"command that only starts work, e.g. enqueueing a job, --until waits instead\n" +
			"until a line matches a regular expression (a line logged while the command\n" +
			"ran counts too), at most --timeout after it exited.",
		Example: "  runr capture api -- curl -s localhost:8080/orders/42\n" +
			"  runr capture backend --errors -- go test ./e2e/...\n" +
			"  runr capture worker --until 'job .* (done|failed)' -- ./enqueue.sh",
		ValidArgsFunction: completeProjectsAndGroups,
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			if dash < 0 || dash == len(args) {
				return withCode(2, errors.New("give the command after --, e.g. runr capture api -- curl localhost:8080"))
			}
			names, command := expandGroups(args[:dash]), args[dash:]
			if lines < 0 {
				return withCode(2, errors.New("--lines can't be negative"))
			}
			var re *regexp.Regexp
			if cmd.Flags().Changed("until") {
				var err error
				if re, err = regexp.Compile(until); err != nil {
					return withCode(2, fmt.Errorf("--until: %w", err))
				}
				if cmd.Flags().Changed("settle") {
					return withCode(2, errors.New("--settle can't be used with --until, which waits for its line instead"))
				}
			} else if cmd.Flags().Changed("timeout") {
				return withCode(2, errors.New("--timeout needs --until"))
			}
			sess, err := control.Pick(runningSessions(cmd.ErrOrStderr()), names, pid)
			if err != nil {
				return withCode(2, err)
			}
			if !knowsStarts(sess.Status) {
				return withCode(2, fmt.Errorf("session %d was started by an older runr; start it again with this one", sess.Status.Pid))
			}

			after := sess.Status.LastSeq
			code, err := child{
				args:  command,
				stdin: cmd.InOrStdin(), stdout: cmd.OutOrStdout(), stderr: cmd.ErrOrStderr(),
			}.run()
			if err != nil {
				return withCode(code, err)
			}

			c := capture{names: names, after: after, re: re, errOut: cmd.ErrOrStderr()}
			if re == nil {
				time.Sleep(settle)
			}
			got, err := c.collect(cmd.Context(), sess.Path, timeout)
			if errors.Is(err, errUntilTimeout) {
				err = fmt.Errorf("no line matched %q within %v after the command exited", until, timeout)
			}
			c.print(cmd.OutOrStdout(), cmd.ErrOrStderr(), got, logLabels(sess.Status, names), errorsOnly, lines)
			switch {
			case err != nil && code == 0:
				return withCode(1, err)
			case err != nil:
				fmt.Fprintln(cmd.ErrOrStderr(), "runr:", err)
			}
			if code != 0 {
				return &exitError{code: code}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return withCode(2, err) })
	cmd.Flags().IntVarP(&lines, "lines", "n", 200, "print at most the last this many lines (0: all that were kept)")
	cmd.Flags().BoolVar(&errorsOnly, "errors", false, "only lines that look like errors (settings.error_pattern) and crashes")
	cmd.Flags().DurationVar(&settle, "settle", 500*time.Millisecond, "after the command exits, wait this long for late lines")
	cmd.Flags().StringVar(&until, "until", "", "after the command exits, wait until a line matches this regular expression")
	cmd.Flags().DurationVar(&timeout, "timeout", time.Minute, "with --until, give up this long after the command exited (0: never)")
	sessionFlag(cmd, &pid)
	return cmd
}

// errUntilTimeout ends a --until wait that took too long.
var errUntilTimeout = errors.New("no line matched in time")

// capture collects what a session logged after a sequence number.
type capture struct {
	names  []string // projects; none: all
	after  uint64   // the session's last Seq before the command ran
	re     *regexp.Regexp
	errOut io.Writer
}

// collect returns the lines logged after c.after. With c.re it follows
// until a line matches; then a timeout (from now; 0: none), the session
// ending or Ctrl+C returns the lines so far with an error.
func (c capture) collect(ctx context.Context, path string, timeout time.Duration) ([]control.Line, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if c.re != nil {
		if timeout > 0 {
			var stop context.CancelFunc
			ctx, stop = context.WithTimeoutCause(ctx, timeout, errUntilTimeout)
			defer stop()
		}
		interrupts := make(chan os.Signal, 1)
		signal.Notify(interrupts, os.Interrupt)
		defer signal.Stop(interrupts)
		go func() {
			select {
			case <-interrupts:
				cancel(errInterrupted)
			case <-ctx.Done():
			}
		}()
	}
	var got []control.Line
	trimmed := map[string]bool{}
	req := control.Request{Op: control.OpLogs, Names: c.names, After: c.after, Follow: c.re != nil}
	err := control.DoContext(ctx, path, req, func(r control.Reply) error {
		for _, name := range r.Trimmed {
			if !trimmed[name] {
				trimmed[name] = true
				fmt.Fprintf(c.errOut, "runr: some of %s's lines were lost: it logged more than runr keeps (scrollback_lines)\n", name)
			}
		}
		if l := r.Line; l != nil {
			got = append(got, *l)
			if c.re != nil && c.re.MatchString(plaintext.StripANSI(l.Text)) {
				return errMatched
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, errMatched):
		return got, nil
	case ctx.Err() != nil:
		return got, context.Cause(ctx)
	case err != nil:
		return got, err
	case c.re != nil:
		return got, errors.New("the session ended before a line matched")
	}
	return got, nil
}

// print writes the header and the lines (only error lines with errorsOnly,
// at most the last n unless n is 0), saying on errOut how many it left out.
func (c capture) print(out, errOut io.Writer, lines []control.Line, labels map[string]string, errorsOnly bool, n int) {
	if errorsOnly {
		var kept []control.Line
		for _, l := range lines {
			if l.Error {
				kept = append(kept, l)
			}
		}
		lines = kept
	}
	if n > 0 && len(lines) > n {
		fmt.Fprintf(errOut, "runr: %d earlier lines left out; -n 0 prints all\n", len(lines)-n)
		lines = lines[len(lines)-n:]
	}
	who := "the session"
	if len(c.names) > 0 {
		who = strings.Join(c.names, ", ")
	}
	switch {
	case len(lines) > 0:
		fmt.Fprintf(out, "── logged by %s ──\n", who)
	case errorsOnly:
		fmt.Fprintf(out, "── no errors logged by %s ──\n", who)
	default:
		fmt.Fprintf(out, "── nothing logged by %s ──\n", who)
	}
	for _, l := range lines {
		fmt.Fprintln(out, logfile.Format(l.Time.Local(), labels[l.Project], l.Runr, l.Text))
	}
}
