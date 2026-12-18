package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func RunLaunchAgents(args []string) (retErr error) {
	output := map[string]any{"success": false}
	defer func() {
		output["success"] = retErr == nil
		if retErr != nil {
			output["reason"] = retErr.Error()
		}
		if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
			retErr = err
		}
	}()
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return errors.New("expected panepals launch-agents <preset>. See panepals help launch-agents")
	}
	selected := args[0]
	source, err := newWorkspaceFlags("launch-agents").source(nil)
	if err != nil {
		return err
	}
	ctx, cancel := defaultInterruptContext()
	defer cancel()
	topology, err := source.Load(ctx)
	if err != nil {
		return err
	}
	presets, err := topology.LaunchPresets()
	if err != nil {
		return err
	}
	preset, ok := presets[selected]
	if !ok {
		names := make([]string, 0, len(presets))
		for name := range presets {
			names = append(names, name)
		}
		sort.Strings(names)
		return fmt.Errorf("unknown preset %q. Available presets: %s", selected, strings.Join(names, ", "))
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	root, err := workspace.CanonicalRoot(cwd, home)
	if err != nil {
		return err
	}
	server, err := workspace.ParseServerContext(os.Getenv("TMUX"))
	if err != nil {
		return errors.New("launch-agents requires a valid TMUX context")
	}

	windowSession := ""
	session := workspace.DefaultLaunchSession(root, selected)
	if pane := os.Getenv("TMUX_PANE"); pane != "" {
		windowSession, session, err = workspace.InvokingLaunchSession(ctx, server, pane)
		if err != nil {
			return fmt.Errorf("invoking tmux pane unavailable: %w", err)
		}
	}
	if len(session) > 128 {
		return errors.New("session name must contain 1 to 128 characters")
	}
	plan := workspace.LaunchPlan{
		Preset: selected, Config: source.Path, BuiltinConfig: source.Builtin,
		CWD: cwd, Workspace: root, Socket: server.Socket, ExpectedPID: server.PID,
		Session: session, WindowSession: windowSession, Shell: os.Getenv("SHELL"),
		Columns: preset.Columns, Home: home, Topology: topology,
	}
	state, err := workspace.DefaultStateRoot(home, os.Getenv("XDG_STATE_HOME"))
	if err != nil {
		return err
	}
	result, err := (workspace.Store{StateRoot: state}).LaunchAgents(ctx, plan)
	output["launch"] = result
	return err
}
