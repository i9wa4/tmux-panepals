package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

const (
	adapterPassEnv         = "PANEPALS_SLACK_PASS"
	heartbeatCollectorMode = "heartbeat-collector"
)

func runAdapter(args []string) error {
	if os.Getenv(adapter.HeartbeatCommandWorkerEnv) == "1" {
		if len(args) != 2 || args[0] != "slack" {
			return errors.New("invalid private heartbeat command request")
		}
		return adapter.RunHeartbeatCommandWorker(args[1])
	}
	if os.Getenv(adapterPassEnv) == heartbeatCollectorMode {
		return runHeartbeatCollector()
	}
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
	heartbeatPath := adapter.HeartbeatConfigPath(source.Path)
	if task := os.Getenv(adapterPassEnv); task != "" {
		if err := os.Unsetenv(adapterPassEnv); err != nil {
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
		destination := task
		g.b.Root = root
		g.b.Destination = destination
		pass := adapter.AdapterPass{}
		if snapshot, err := adapter.ReadHeartbeat(heartbeatPath); err == nil {
			pass.HeartbeatInterval = snapshot.Interval
		} else if !errors.Is(err, os.ErrNotExist) {
			_, _ = fmt.Fprintln(os.Stderr, "heartbeat configuration skipped:", err)
		}
		admitted, err := admitHeartbeatCapture(ctx, g.b, func() error {
			return g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false)
		}, func(capture *adapter.HeartbeatCapture) (bool, error) {
			return g.c.mail.DeliverScheduledHeartbeat(ctx, g.rt, g.b, capture.Occurrence.ID, capture.Occurrence.DueAt, []byte(capture.Body))
		})
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, "heartbeat capture could not be admitted")
		}
		imported := 0
		err = adapter.SyncSlack(ctx, dir, destination, func(route func(adapter.Report) bool) adapter.Exchange {
			return func(parent context.Context, name string, body []byte) (adapter.Batch, error) {
				ctx, stop := context.WithTimeout(parent, 40*time.Second)
				defer stop()
				var batch adapter.Batch
				if name != "" {
					imported++
					if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
						return batch, err
					}
					_, err := g.c.mail.DeliverSlackMentionInput(ctx, g.rt, g.b, name, body)
					if errors.Is(err, workspace.ErrSlackMentionArchiveLimit) {
						_, _ = fmt.Fprintln(os.Stderr, err)
						return batch, nil
					}
					return batch, err
				}
				if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
					return batch, err
				}
				result, err := g.c.mail.SyncAdapter(ctx, g.rt, g.b, route)
				if err != nil {
					return batch, err
				}
				pass.More = result.More || len(result.Reports) > 0
				return adapter.Batch{Root: root, Reports: result.Reports}, nil
			}
		})
		pass.More = pass.More || admitted || imported >= adapter.QueueLimit
		return errors.Join(err, json.NewEncoder(os.Stdout).Encode(pass))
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
	heartbeat := adapter.HeartbeatDriver{
		Path: heartbeatPath,
		Start: func(ctx context.Context, destination string, due time.Time, interval time.Duration) (<-chan error, error) {
			binding := g.b
			binding.Root, binding.Destination = root, destination
			return startHeartbeatCollector(ctx, exe, heartbeatPath, binding, due, interval)
		},
	}
	return adapter.Slack(ctx, dir, heartbeat, func(destination string) (adapter.AdapterPass, error) {
		worker := exec.CommandContext(ctx, exe, "adapter", "slack")
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "SLACK_APP_TOKEN=") && !strings.HasPrefix(entry, "SLACK_USER_TOKEN=") {
				worker.Env = append(worker.Env, entry)
			}
		}
		worker.Env = append(worker.Env, adapterPassEnv+"="+destination)
		worker.ExtraFiles = []*os.File{lock}
		worker.Stderr = os.Stderr
		raw, err := worker.Output()
		var pass adapter.AdapterPass
		decodeErr := json.Unmarshal(raw, &pass)
		return pass, errors.Join(err, decodeErr)
	})
}

type heartbeatCollectorRequest struct {
	Path       string
	Interval   time.Duration
	Occurrence adapter.HeartbeatOccurrence
}

func startHeartbeatCollector(ctx context.Context, exe, path string, binding workspace.ExternalBinding, due time.Time, interval time.Duration) (<-chan error, error) {
	occurrence, file, err := adapter.BeginHeartbeatOccurrence(binding.Root, binding.Key(), due)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	raw, err := json.Marshal(heartbeatCollectorRequest{Path: path, Interval: interval, Occurrence: occurrence})
	if err != nil {
		return nil, err
	}
	worker := exec.CommandContext(ctx, exe, "adapter", "slack")
	worker.Env = append(adapter.HeartbeatWorkerEnvironment(), adapterPassEnv+"="+heartbeatCollectorMode)
	worker.ExtraFiles = []*os.File{file}
	worker.Stdin = bytes.NewReader(raw)
	worker.Stderr = os.Stderr
	worker.Cancel = func() error { return worker.Process.Signal(syscall.SIGTERM) }
	worker.WaitDelay = 3 * time.Second
	if err := worker.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- worker.Wait() }()
	return done, nil
}

func runHeartbeatCollector() error {
	file := os.NewFile(3, "heartbeat-capture")
	if file == nil {
		return errors.New("missing private heartbeat capture descriptor")
	}
	defer func() { _ = file.Close() }()
	syscall.CloseOnExec(3)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var request heartbeatCollectorRequest
	dec := json.NewDecoder(io.LimitReader(os.Stdin, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&request) != nil || dec.Decode(new(json.RawMessage)) != io.EOF || !request.Occurrence.Valid() {
		return errors.New("invalid private heartbeat request")
	}
	if err := adapter.VerifyHeartbeatCaptureDescriptor(file, request.Occurrence); err != nil {
		return err
	}
	snapshot, err := adapter.ReadHeartbeat(request.Path)
	if err != nil || snapshot.Interval != request.Interval {
		return errors.New("scheduled heartbeat configuration unavailable or changed")
	}
	body, err := adapter.CollectHeartbeat(ctx, snapshot, filepath.Dir(request.Path), func(reason string) {
		_, _ = fmt.Fprintln(os.Stderr, reason)
	})
	if err != nil {
		return err
	}
	return adapter.SealHeartbeatCapture(file, request.Occurrence, body)
}

func admitHeartbeatCapture(ctx context.Context, binding workspace.ExternalBinding, prepare func() error, deliver func(*adapter.HeartbeatCapture) (bool, error)) (bool, error) {
	capture, err := adapter.NextHeartbeatCapture(ctx, binding.Root, binding.Key())
	if err != nil || capture == nil {
		return false, err
	}
	if err := prepare(); err != nil {
		// Nothing has attempted publication. Keep the exact sealed capture
		// eligible for a later pass while normal Slack work continues.
		return true, err
	}
	_, err = deliver(capture)
	disposition := adapter.HeartbeatAdmitted
	switch {
	case err == nil:
	case errors.Is(err, workspace.ErrScheduledHeartbeatArchiveLimit):
		disposition = adapter.HeartbeatArchiveTooLarge
	case errors.Is(err, workspace.ErrLocalPublicationConflict):
		disposition = adapter.HeartbeatHeld
	default:
		// Retry by the same occurrence identity. The workspace path checks
		// for an exact prior publication before attempting any new link.
		return true, err
	}
	return true, errors.Join(err, adapter.FinishHeartbeatCapture(binding.Root, *capture, disposition))
}
