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
	minimumDaemonInterval = time.Second
)

type daemonOptions struct {
	Config string
	Pane   string
	Every  time.Duration
	Task   string
	// Args follows the task and is passed through unchanged to the child. Heartbeat startup also verifies its destination.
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
		return options, errors.New("daemon requires -- heartbeat --from SOURCE --to RECIPIENT or -- external DESTINATION")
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
	case len(task) == 2 && task[0] == "external" && validDestination.MatchString(task[1]):
		if everyProvided {
			return options, errors.New("external does not take --every")
		}
	default:
		return options, errors.New("daemon allows only heartbeat --from SOURCE --to RECIPIENT or external DESTINATION after --")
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

func daemonNextDue(ctx context.Context, options daemonOptions) (time.Time, error) {
	if options.Every > 0 {
		return time.Now().Add(options.Every), nil
	}
	f := newWorkspaceFlags("daemon")
	var args []string
	if options.Config != "" {
		args = []string{"--config", options.Config}
	}
	source, err := f.source(args)
	if err != nil {
		return time.Time{}, err
	}
	topology, err := source.Load(ctx)
	if err != nil {
		return time.Time{}, err
	}
	route, err := heartbeatRouteArgs(options.Args)
	if err != nil {
		return time.Time{}, err
	}
	if err = validateHeartbeatTarget(topology, source.Builtin, route); err != nil {
		return time.Time{}, err
	}
	every, err := time.ParseDuration(topology.HeartbeatEvery)
	if err != nil || every < minimumDaemonInterval {
		return time.Time{}, errors.New("missing or invalid heartbeat interval")
	}
	return time.Now().Add(every), nil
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
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return daemonChildExitError{commandExitError{code: exit.ExitCode()}}
		}
		return err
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
	ctx, stop := defaultInterruptContext()
	defer stop()
	if options.Task == "external" {
		return runExternal(ctx, options)
	}
	pane, _, err := daemonStartupPane(ctx, &options)
	if err != nil {
		return err
	}
	options.Pane = pane
	_, _ = fmt.Fprintf(os.Stderr, "panepals daemon: startup caller pane %s\n", pane)
	return daemonLoop(ctx, func(ctx context.Context) (time.Time, error) { return daemonNextDue(ctx, options) }, func(ctx context.Context) error { return daemonRunChild(ctx, options) })
}
