package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

const (
	minimumDaemonInterval        = time.Second
	maximumScheduleResponseBytes = 4096
)

type daemonOptions struct {
	Config string
	Pane   string
	Every  time.Duration
	Task   string
	// Args follows the task and is passed through unchanged to the child and
	// to the schedule query. Heartbeat startup also verifies its destination.
	Args            []string
	heartbeatCaller workspace.CallerIdentity
}

// The child has already written its own stderr. The public CLI must forward
// only its exit status, without adding a daemon-owned error line.
type daemonChildExitError struct{ commandExitError }

func (daemonChildExitError) Reported() bool { return true }

func parseDaemonArgs(args []string) (daemonOptions, error) {
	var options daemonOptions
	separator := -1
	for i, arg := range args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 {
		return options, errors.New("daemon requires -- heartbeat --from SOURCE --to RECIPIENT or -- sync-gh-issue ISSUE_URL or -- sync-slack")
	}
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&options.Config, "config", "", "selected panepals.md")
	fs.DurationVar(&options.Every, "every", 0, "scheduling override")
	if err := ValidateFlagDuplicates(fs, args[:separator]); err != nil {
		return options, err
	}
	if err := fs.Parse(args[:separator]); err != nil || fs.NArg() != 0 {
		return options, errors.New("invalid daemon options")
	}
	configProvided := false
	everyProvided := false
	fs.Visit(func(option *flag.Flag) {
		if option.Name == "config" {
			configProvided = true
		}
		if option.Name == "every" {
			everyProvided = true
		}
	})
	if configProvided && options.Config == "" {
		return options, errors.New("--config requires an absolute file path")
	}
	task := args[separator+1:]
	switch {
	case len(task) > 0 && task[0] == heartbeatRole:
		if _, err := heartbeatRouteArgs(task[1:]); err != nil {
			return options, err
		}
	case len(task) == 1 && task[0] == "sync-slack":
		if everyProvided {
			return options, errors.New("sync-slack is continuous; omit --every")
		}
	case len(task) == 2 && task[0] == "sync-gh-issue" && task[1] != "" && !strings.HasPrefix(task[1], "-"):
	default:
		return options, errors.New("daemon allows only heartbeat --from SOURCE --to RECIPIENT or sync-gh-issue ISSUE_URL or sync-slack after --")
	}
	if everyProvided && options.Every < minimumDaemonInterval {
		return options, errors.New("--every must be at least 1s")
	}
	if options.Config != "" && !filepath.IsAbs(options.Config) {
		return options, errors.New("--config must be absolute")
	}
	options.Task, options.Args = task[0], task[1:]
	return options, nil
}

func daemonChildArgs(options daemonOptions, command string) []string {
	args := []string{}
	if options.Config != "" {
		args = append(args, "--config", options.Config)
	}
	args = append(args, command, options.Task)
	return append(args, options.Args...)
}

func daemonNextDue(ctx context.Context, options daemonOptions) (time.Time, error) {
	if options.Every > 0 {
		return time.Now().Add(options.Every), nil
	}
	path, err := exec.LookPath("panepals")
	if err != nil {
		return time.Time{}, err
	}
	cmd := exec.CommandContext(ctx, path, daemonChildArgs(options, "schedule-next")...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return time.Time{}, err
	}
	var stderr *daemonGithubSyncLog
	if options.Task == "sync-gh-issue" {
		stderr = newDaemonGithubSyncLog(os.Stderr, "ERROR")
		cmd.Stderr = stderr
		defer func() { _ = stderr.Flush() }()
	} else {
		cmd.Stderr = os.Stderr
	}
	if err := cmd.Start(); err != nil {
		return time.Time{}, err
	}
	output, readErr := io.ReadAll(io.LimitReader(stdout, maximumScheduleResponseBytes+1))
	if len(output) > maximumScheduleResponseBytes {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return time.Time{}, errors.New("schedule-next response exceeds 4096 bytes")
	}
	if readErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return time.Time{}, readErr
	}
	if err := cmd.Wait(); err != nil {
		if stderr != nil {
			_ = stderr.Flush()
			var exit *exec.ExitError
			if stderr.Lines() > 0 && errors.As(err, &exit) {
				return time.Time{}, daemonChildExitError{commandExitError{code: exit.ExitCode()}}
			}
		}
		return time.Time{}, err
	}
	var result scheduleResult
	if err := json.Unmarshal(output, &result); err != nil || result.Command != options.Task {
		return time.Time{}, errors.New("invalid schedule-next response")
	}
	every, err := time.ParseDuration(result.Every)
	if err != nil || every < minimumDaemonInterval {
		return time.Time{}, errors.New("schedule-next interval must be at least 1s")
	}
	due, err := time.Parse(time.RFC3339Nano, result.NextDueAt)
	if err != nil {
		return time.Time{}, errors.New("invalid schedule-next due time")
	}
	return boundedDaemonDue(time.Now(), due, every), nil
}

// A current CLI may return a near-future due time. Keep its later schedule,
// but never let an old resident daemon start two work children too closely.
func boundedDaemonDue(now, due time.Time, every time.Duration) time.Time {
	if !due.After(now) {
		// A slow query can consume the whole interval. Rebase instead of spin.
		return now.Add(every)
	}
	if minimum := now.Add(minimumDaemonInterval); due.Before(minimum) {
		return minimum
	}
	return due
}

func daemonRunChild(ctx context.Context, options daemonOptions) error {
	var heartbeatIdentity []byte
	if options.heartbeatCaller != (workspace.CallerIdentity{}) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		if err := options.heartbeatCaller.Verify(ctx, home); err != nil {
			return fmt.Errorf("heartbeat daemon child admission: %w", err)
		}
		heartbeatIdentity, err = json.Marshal(options.heartbeatCaller)
		if err != nil {
			return err
		}
	}
	path, err := exec.LookPath("panepals")
	if err != nil {
		return err
	}
	args := []string{}
	if options.Config != "" {
		args = append(args, "--config", options.Config)
	}
	args = append(args, options.Task)
	args = append(args, options.Args...)
	cmd := exec.CommandContext(ctx, path, args...)
	if options.Pane != "" {
		cmd.Env = append(os.Environ(), "TMUX_PANE="+options.Pane)
	}
	if len(heartbeatIdentity) != 0 {
		cmd.Env = append(cmd.Env, heartbeatCallerEnv+"="+string(heartbeatIdentity))
	}
	cmd.Stdin = strings.NewReader("") // current CLI loads the selected default
	var stdout, stderr *daemonGithubSyncLog
	if options.Task == "sync-gh-issue" {
		cmd.Env = append(cmd.Environ(), githubDaemonEnv+"=1")
		stdout = newDaemonGithubSyncLog(os.Stdout, "INFO")
		stderr = newDaemonGithubSyncLog(os.Stderr, "ERROR")
		cmd.Stdout, cmd.Stderr = stdout, stderr
	} else {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		if stdout != nil {
			_ = stdout.Flush()
			_ = stderr.Flush()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if stderr != nil && stderr.Lines() == 0 {
				_, _ = fmt.Fprintf(stderr, "child exited with status %d\n", exit.ExitCode())
			}
			return daemonChildExitError{commandExitError{code: exit.ExitCode()}}
		}
		return err
	}
	if stdout != nil {
		_ = stdout.Flush()
		_ = stderr.Flush()
	}
	return nil
}

func daemonLoop(ctx context.Context, next func(context.Context) (time.Time, error), run func(context.Context) error) error {
	for {
		due, err := next(ctx)
		if err != nil {
			return err
		}
		wait := time.Until(due)
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		if err := run(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

// daemonStartupPane verifies the heartbeat caller and destination, or selects
// the configured interface for sync. The child rechecks its own route.
func daemonStartupPane(ctx context.Context, options *daemonOptions) (string, string, error) {
	f := newWorkspaceFlags("daemon")
	args := []string{}
	if options.Config != "" {
		args = []string{"--config", options.Config}
	}
	source, err := f.source(args)
	if err != nil {
		return "", "", err
	}
	if options.Task == heartbeatRole {
		route, err := heartbeatRouteArgs(options.Args)
		if err != nil {
			return "", "", err
		}
		opened, err := openWorkspaceCommandWithPlainCaller(ctx, source, route, workspace.CallerIdentity{})
		if err != nil {
			return "", "", fmt.Errorf("heartbeat daemon startup: %w", err)
		}
		options.heartbeatCaller = opened.runtime.HeartbeatCaller
		return opened.runtime.Pane, "", nil
	}
	return syncInterfacePane(ctx, source, options.Task+" daemon")
}

func syncInterfacePane(ctx context.Context, source config.Source, task string) (string, string, error) {
	topology, err := source.Load(ctx)
	if err != nil {
		return "", "", err
	}
	server, err := workspace.ParseServerContext(os.Getenv("TMUX"))
	if err != nil {
		return "", "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	rt := workspace.Tmux{
		Socket: server.Socket, Pane: os.Getenv("TMUX_PANE"), Home: home, Roles: topology.Nodes,
		ConfigPath: source.Path, BuiltinConfig: source.Builtin, ConfigFingerprint: workspace.StatusConfigFingerprint(topology),
	}
	pane, role, err := rt.FindUniqueRolePane(ctx, []string{topology.InterfaceNode})
	if err != nil {
		return "", "", fmt.Errorf("%s startup: %w", task, err)
	}
	return pane, role, nil
}

// RunDaemon is a foreground scheduler. It verifies the startup pane; the
// work child still owns current config, identity and delivery.
func RunDaemon(args []string) error {
	options, err := parseDaemonArgs(args)
	if err != nil {
		return err
	}
	if options.Task == "sync-slack" {
		if options.Config != "" {
			return RunWorkspaceSlackSync([]string{"--config", options.Config})
		}
		return RunWorkspaceSlackSync(nil)
	}
	ctx, stop := defaultInterruptContext()
	defer stop()
	pane, role, err := daemonStartupPane(ctx, &options)
	if err != nil {
		if options.Task == "sync-gh-issue" {
			detail := strings.TrimPrefix(err.Error(), "sync-gh-issue daemon startup: ")
			_, _ = fmt.Fprintln(newDaemonGithubSyncLog(os.Stderr, "ERROR"), "startup: "+detail)
			return daemonLoggedError{err}
		}
		return err
	}
	options.Pane = pane
	if options.Task == "sync-gh-issue" {
		_, _ = fmt.Fprintf(newDaemonGithubSyncLog(os.Stderr, "INFO"), "startup caller %s pane %s\n", role, pane)
	} else {
		_, _ = fmt.Fprintf(os.Stderr, "panepals daemon: startup caller pane %s\n", pane)
	}
	return daemonLoop(ctx, func(ctx context.Context) (time.Time, error) {
		due, err := daemonNextDue(ctx, options)
		if err != nil && options.Task == "sync-gh-issue" {
			var reported interface{ Reported() bool }
			if errors.As(err, &reported) && reported.Reported() {
				return due, err
			}
			_, _ = fmt.Fprintf(newDaemonGithubSyncLog(os.Stderr, "ERROR"), "schedule: %v\n", err)
			return due, daemonLoggedError{err}
		}
		return due, err
	}, func(ctx context.Context) error {
		err := daemonRunChild(ctx, options)
		if err != nil && options.Task == "sync-gh-issue" {
			var reported interface{ Reported() bool }
			if errors.As(err, &reported) && reported.Reported() {
				return err
			}
			_, _ = fmt.Fprintf(newDaemonGithubSyncLog(os.Stderr, "ERROR"), "child: %v\n", err)
			return daemonLoggedError{err}
		}
		return err
	})
}
