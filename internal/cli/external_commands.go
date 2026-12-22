package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func externalInterface(ctx context.Context, options daemonOptions) (externalSyncChannel, error) {
	pane, _, err := daemonStartupPane(ctx, &options)
	if err != nil {
		return externalSyncChannel{}, err
	}
	f := newWorkspaceFlags("daemon")
	var args []string
	if options.Config != "" {
		args = []string{"--config", options.Config}
	}
	source, err := f.source(args)
	if err != nil {
		return externalSyncChannel{}, err
	}
	c, err := openWorkspaceCommandAtPane(ctx, source, heartbeatRoute{}, workspace.CallerIdentity{}, pane)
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

func runExternal(ctx context.Context, options daemonOptions) error {
	g, err := externalInterface(ctx, options)
	if err != nil {
		return err
	}
	if g.c.topology.ExternalRoot != "" {
		return errors.New("remove legacy external mailbox settings before attaching an adapter")
	}
	g.b.Root = externalDirectory(g.c.mail.Store.StateRoot)
	g.b.Destination = options.Args[0]
	lock, err := lockAdapter(g.b.Root, g.rt.SessionIdentity(), g.b.Destination)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req struct{ Name, Body string }
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if req.Name != "" {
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
		var reports []workspace.ExternalReport
		if req.Name == "" {
			reports, err = g.c.mail.ExternalReports(ctx, g.rt, g.b)
			if err != nil {
				return err
			}
		}
		if err := enc.Encode(struct {
			Root    string
			Reports []workspace.ExternalReport
		}{g.b.Root, reports}); err != nil {
			return err
		}
	}
}
func externalDirectory(state string) string { return filepath.Join(state, "external") }

type externalSyncChannel struct {
	c  workspaceCommand
	rt workspace.NamedRuntime
	b  workspace.ExternalBinding
}

func (g externalSyncChannel) Intake(ctx context.Context) error {
	if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
		return err
	}
	for scan := 0; scan < 8; scan++ {
		var result workspace.ExternalSync
		err := retryWorkspaceAdmission(ctx, func() (bool, error) {
			var err error
			result, err = g.c.mail.SyncExternal(ctx, g.rt, g.b)
			return len(result.Accepted) == 0 && len(result.Published) == 0, err
		})
		if err != nil {
			return err
		}
		if !result.More {
			return nil
		}
	}
	return errors.New("channel intake still has more items; run the sync command again")
}
