package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func externalInterface(ctx context.Context, source config.Source) (externalSyncChannel, error) {
	pane, _, err := syncInterfacePane(ctx, source, "external")
	if err != nil {
		return externalSyncChannel{}, err
	}
	c, err := openWorkspaceCommandAtPane(ctx, source, pane)
	if err != nil {
		return externalSyncChannel{}, err
	}
	rt, err := c.namedCaller(ctx)
	if err != nil {
		return externalSyncChannel{}, err
	}
	if c.caller.Caller.Role != c.topology.InterfaceNode {
		return externalSyncChannel{}, errors.New("external requires the verified interface pane")
	}

	b := workspace.ExternalBinding{Workspace: c.caller.Root, Session: rt.Name(), Node: c.topology.InterfaceNode}
	return externalSyncChannel{c: c, rt: rt, b: b}, nil
}

// RunExternal exchanges one request with a verified interface.
func RunExternal(args []string) error {
	f := newWorkspaceFlags("external")
	source, err := f.source(args)
	if err != nil {
		return err
	}
	local := f.fs.NArg() == 0
	if !local && (f.fs.NArg() != 1 || !validDestination.MatchString(f.fs.Arg(0))) {
		return errors.New("external requires a destination ID")
	}
	var req struct{ Name, Body string }
	if !defaultStdinIsTerminal(os.Stdin) {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 256*1024+1))
		if err != nil {
			return err
		}
		if len(raw) > 256*1024 {
			return errors.New("external request too large")
		}
		if local {
			req.Body = string(raw)
		} else if len(raw) > 0 {
			if err := json.Unmarshal(raw, &req); err != nil {
				return err
			}
		}
	}
	if local && req.Body == "" {
		return errors.New("expected local message on stdin")
	}
	if !local && (req.Name == "") != (req.Body == "") {
		return errors.New("supply both name and body")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g, err := externalInterface(ctx, source)
	if err != nil {
		return err
	}
	if g.c.topology.ExternalRoot != "" {
		return errors.New("remove legacy external mailbox settings before attaching an adapter")
	}
	g.b.Root = workspace.AdapterRoot(g.c.mail.Store.StateRoot, g.b.Session)
	g.b.Destination = f.fs.Arg(0)
	if local {
		g.b.Destination, err = workspace.ExternalDestination(g.b.Root, g.b.Workspace, g.b.Session, g.b.Node)
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(g.b.Root), 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(g.b.Root, "workspace.json")); !os.IsNotExist(err) {
		return errors.New("external conflicts with existing workspace state")
	}
	if local {
		if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
			return err
		}
		if err := retryWorkspaceAdmission(ctx, func() (bool, error) {
			wrote, err := g.c.mail.DeliverLocalExternalInput(ctx, g.rt, g.b, []byte(req.Body))
			return !wrote, err
		}); err != nil {
			return err
		}
	} else if req.Name != "" {
		if err := retryWorkspaceAdmission(ctx, func() (bool, error) {
			wrote, err := g.c.mail.DeliverExternalInput(ctx, g.rt, g.b, req.Name, []byte(req.Body))
			return !wrote, err
		}); err != nil {
			return err
		}
	}
	if err := g.Intake(ctx); err != nil {
		return err
	}
	if local {
		return nil
	}
	var reports []workspace.ExternalReport
	if req.Name == "" {
		reports, err = g.c.mail.ExternalReports(ctx, g.rt, g.b)
		if err != nil {
			return err
		}
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Root    string
		Reports []workspace.ExternalReport
	}{g.b.Root, reports})
}

type externalSyncChannel struct {
	c  workspaceCommand
	rt workspace.NamedRuntime
	b  workspace.ExternalBinding
}

func (g externalSyncChannel) Intake(ctx context.Context) error {
	if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
		return err
	}
	return intakeExternalBatches(ctx, func() (workspace.ExternalSync, error) {
		return g.c.mail.SyncExternal(ctx, g.rt, g.b)
	})
}

func intakeExternalBatches(ctx context.Context, scan func() (workspace.ExternalSync, error)) error {
	for pass := 0; pass < 8; pass++ {
		var result workspace.ExternalSync
		err := retryWorkspaceAdmission(ctx, func() (bool, error) {
			var err error
			result, err = scan()
			return len(result.Accepted) == 0 && len(result.Published) == 0, err
		})
		if err != nil {
			return err
		}
		if !result.More {
			return nil
		}
	}
	return errors.New("channel intake still has more items; run panepals external again with the same destination and {} on stdin")
}

var validDestination = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)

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
