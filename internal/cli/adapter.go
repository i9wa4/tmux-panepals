package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/adapter"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func runAdapter(args []string) error {
	if isSubcommandHelpRequest(args) {
		RunHelp([]string{"external"})
		return nil
	}
	f := newWorkspaceFlags("adapter")
	source, err := f.source(args)
	if err != nil {
		return err
	}
	if f.fs.NArg() != 1 || f.fs.Arg(0) != "slack" {
		return errors.New("usage: panepals adapter slack")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	g, err := externalInterface(ctx, source)
	if err != nil {
		return err
	}
	if g.c.topology.ExternalRoot != "" || g.c.topology.ExternalNode == "" {
		return errors.New("configure one external_node and remove legacy external mailbox settings")
	}
	state := g.c.mail.Store.StateRoot
	root := workspace.AdapterRoot(state, g.b.Session)
	if err = os.MkdirAll(filepath.Dir(root), 0o700); err != nil {
		return err
	}
	if _, err = os.Lstat(filepath.Join(state, "external", "workspace.json")); !os.IsNotExist(err) {
		return errors.New("external conflicts with existing workspace state")
	}
	lock, err := adapter.Lock(root)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	// Pin the original session but rediscover the interface after pane replacement.
	original := g.b
	return adapter.Slack(ctx, filepath.Join(root, "queue"), func(destination string, route func(string) bool) adapter.Exchange {
		var nextRecovery time.Time
		var last [2]time.Time
		var active bool
		var pending = true
		return func(parent context.Context, name string, body []byte) (adapter.Batch, error) {
			ctx, stop := context.WithTimeout(parent, 40*time.Second)
			defer stop()
			var batch adapter.Batch
			stamp, ok := mailStamp(root)
			if name == "" && !pending && ok && stamp == last && time.Now().Before(nextRecovery) {
				if active {
					debug.FreeOSMemory()
					active = false
				}
				return batch, nil
			}
			active = true
			live, err := externalInterface(ctx, source)
			if err != nil {
				return batch, err
			}
			if live.b.Session != original.Session || live.b.Workspace != original.Workspace || live.b.Node != original.Node {
				return batch, errors.New("adapter session, workspace or interface changed")
			}
			live.b.Root = root
			live.b.Destination = destination
			pending = true
			if name != "" {
				_, err = live.c.mail.DeliverExternalInput(ctx, live.rt, live.b, name, body)
				return batch, err
			}
			if err = live.c.prepareRecipientContext(ctx, live.c.topology.InterfaceNode, false); err != nil {
				return batch, err
			}
			result, err := live.c.mail.SyncAdapter(ctx, live.rt, live.b, route)
			if err != nil {
				return batch, err
			}
			last = stamp
			pending = result.More || len(result.Reports) > 0
			nextRecovery = time.Now().Add(10 * time.Minute)
			return adapter.Batch{Root: root, Reports: result.Reports}, nil
		}
	})
}

// Capture before scanning so concurrent publications wake the next pass.
func mailStamp(root string) (stamp [2]time.Time, ok bool) {
	for i, box := range []string{"inbox", "outbox"} {
		info, err := os.Stat(filepath.Join(root, box))
		if err != nil {
			return stamp, false
		}
		stamp[i] = info.ModTime()
	}
	return stamp, true
}
