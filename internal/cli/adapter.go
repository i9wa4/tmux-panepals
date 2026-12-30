package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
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
	dir := filepath.Join(root, "queue")
	const pass = "PANEPALS_SLACK_PASS"
	if task := os.Getenv(pass); task != "" {
		if err := os.Unsetenv(pass); err != nil {
			return err
		}
		// The parent retains the session lock while this executable runs once.
		lock := os.NewFile(3, "adapter-lock")
		if lock == nil {
			return errors.New("missing adapter lock")
		}
		defer func() { _ = lock.Close() }()
		syscall.CloseOnExec(3)
		held, err := lock.Stat()
		if err != nil {
			return err
		}
		expected, err := os.Lstat(filepath.Join(root, ".adapter.lock"))
		if err != nil || !os.SameFile(held, expected) || syscall.Flock(3, syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			return errors.New("invalid adapter session lock")
		}
		destination, mode, _ := strings.Cut(task, ":")
		g.b.Root = root
		g.b.Destination = destination
		active := mode == "mail"
		more := false
		imported := 0
		err = adapter.SyncSlack(ctx, dir, destination, func(route func(string) bool) adapter.Exchange {
			return func(parent context.Context, name string, body []byte) (adapter.Batch, error) {
				ctx, stop := context.WithTimeout(parent, 40*time.Second)
				defer stop()
				var batch adapter.Batch
				if name != "" {
					active = true
					imported++
					_, err := g.c.mail.DeliverExternalInput(ctx, g.rt, g.b, name, body)
					return batch, err
				}
				if !active {
					return batch, nil
				}
				if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
					return batch, err
				}
				result, err := g.c.mail.SyncAdapter(ctx, g.rt, g.b, route)
				if err != nil {
					return batch, err
				}
				more = result.More || len(result.Reports) > 0
				return adapter.Batch{Root: root, Reports: result.Reports}, nil
			}
		})
		if err != nil {
			return err
		}
		if more || imported >= adapter.QueueLimit {
			_, err = fmt.Fprint(os.Stdout, "more")
		}
		return err
	}
	lock, err := adapter.Lock(root)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return adapter.Slack(ctx, dir, func(destination string, active bool) (bool, error) {
		mode := "history"
		if active {
			mode = "mail"
		}
		worker := exec.CommandContext(ctx, exe, "adapter", "slack")
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "SLACK_APP_TOKEN=") && !strings.HasPrefix(entry, "SLACK_USER_TOKEN=") {
				worker.Env = append(worker.Env, entry)
			}
		}
		worker.Env = append(worker.Env, pass+"="+destination+":"+mode)
		worker.ExtraFiles = []*os.File{lock}
		worker.Stderr = os.Stderr
		raw, err := worker.Output()
		return bytes.Equal(raw, []byte("more")), err
	})
}
