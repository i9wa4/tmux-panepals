package adapter

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

func enqueue(dir, name string, body []byte) (resultErr error) {
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, os.Remove(f.Name())) }()
	_, err = f.Write(body)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	// Publish only complete files. Repeated deliveries share a queue entry.
	if err := os.Link(f.Name(), filepath.Join(dir, name)); !errors.Is(err, os.ErrExist) {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

func Lock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".adapter.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("adapter already running or unavailable: %w", err)
	}
	return f, nil
}

type AdapterPass struct {
	More              bool
	HeartbeatInterval time.Duration
}

type HeartbeatDriver struct {
	Path  string
	Start func(context.Context, string, time.Time, time.Duration) (<-chan error, error)
}

func heartbeatFileChanged(path string, before os.FileInfo) (os.FileInfo, bool) {
	after, _ := os.Stat(path)
	if before == nil || after == nil {
		return after, (before == nil) != (after == nil)
	}
	return after, !os.SameFile(before, after) || before.Size() != after.Size() ||
		before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime())
}

func Slack(ctx context.Context, dir string, heartbeat HeartbeatDriver, run func(string) (AdapterPass, error)) error {
	// Keep the runtime scavenger responsive to bursts without overriding
	// a tighter operator limit. This is a soft Go memory budget, not an RSS cap.
	previous := debug.SetMemoryLimit(-1)
	if previous > 32<<20 {
		debug.SetMemoryLimit(32 << 20)
		defer debug.SetMemoryLimit(previous)
	}
	app := os.Getenv("SLACK_APP_TOKEN")
	if app == "" {
		return errors.New("set SLACK_APP_TOKEN")
	}
	s, err := newBridge(ctx)
	if err != nil {
		return err
	}
	queue, err := s.pending(dir)
	if err != nil {
		return err
	}
	// Run once before subscribing to establish the binding.
	destination := s.team + "-" + s.channel
	root := filepath.Dir(dir)
	previousStamp, _ := mailStamp(root)
	heartbeatStamp, _ := heartbeatFileChanged(heartbeat.Path, nil)
	pass, err := run(destination)
	if err != nil {
		return err
	}
	pending := pass.More
	interval := pass.HeartbeatInterval
	var cadence HeartbeatCadence
	cadence.Due(time.Now(), interval, false)
	s.client.CloseIdleConnections()
	debug.FreeOSMemory()
	var dirty atomic.Bool
	s.dirty = &dirty
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	var collecting <-chan error
	defer func() {
		cancel()
		<-done
		if collecting != nil {
			<-collecting //nolint:errcheck // Wait for collector shutdown after cancellation. The result does not affect teardown.
		}
	}()
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			if err := s.socket(ctx, app, queue); err != nil && ctx.Err() == nil {
				log.Printf("Slack reconnect: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
	nextRecovery := time.Now().Add(10 * time.Minute)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-collecting:
			collecting = nil
			pending = true
			if err != nil && ctx.Err() == nil {
				log.Print("heartbeat collection held or skipped")
			}
		case now := <-ticker.C:
			stamp, ok := mailStamp(root)
			changedStamp, changed := heartbeatFileChanged(heartbeat.Path, heartbeatStamp)
			heartbeatStamp = changedStamp
			received := dirty.Swap(false)
			if received || pending || changed || !ok || stamp != previousStamp || now.After(nextRecovery) {
				previousStamp = stamp
				pass, err := run(destination)
				if received {
					// The handoff is durable. Scavenge once per burst, never on idle ticks.
					debug.FreeOSMemory()
				}
				pending = pass.More || err != nil
				if err != nil {
					if changed {
						interval = 0
					}
					if ctx.Err() == nil {
						log.Printf("Slack sync: %v", err)
					}
				} else {
					interval = pass.HeartbeatInterval
					nextRecovery = now.Add(10 * time.Minute)
				}
			}
			if due := cadence.Due(time.Now(), interval, collecting != nil); !due.IsZero() && heartbeat.Start != nil {
				var err error
				collecting, err = heartbeat.Start(ctx, destination, due, interval)
				if err != nil && ctx.Err() == nil {
					log.Print("could not start the scheduled heartbeat collector")
				}
			}
		}
	}
}

func (s slackBridge) socket(ctx context.Context, app, queue string) error {
	r, err := s.call(ctx, "apps.connections.open", app, map[string]any{})
	if err != nil {
		return err
	}
	if !strings.HasPrefix(r.URL, "wss://") {
		return errors.New("invalid Socket Mode URL")
	}
	c, _, err := websocket.DefaultDialer.DialContext(ctx, r.URL, nil)
	if err != nil {
		return errors.New("socket mode dial failed")
	}
	defer func() { _ = c.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	c.SetReadLimit(4 << 20)
	refresh := func() error { return c.SetReadDeadline(time.Now().Add(90 * time.Second)) }
	ping := c.PingHandler()
	c.SetPingHandler(func(msg string) error {
		if err := refresh(); err != nil {
			return err
		}
		return ping(msg)
	})
	for {
		if err = refresh(); err != nil {
			return err
		}
		_, raw, err := c.ReadMessage()
		if err != nil {
			return errors.New("socket mode disconnected")
		}
		var e slackEnvelope
		if !slackJSONObject(raw, &e, "type", "envelope_id", "payload") {
			return errors.New("invalid Socket Mode event")
		}
		if e.Type == "disconnect" {
			return nil
		}
		if e.Type != "events_api" || e.ID == "" {
			continue
		}
		if err = s.receive(queue, e); err != nil {
			return err
		}

		if err = c.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
			return err
		}
		if err = c.WriteJSON(map[string]string{"envelope_id": e.ID}); err != nil {
			return errors.New("socket mode acknowledgment failed")
		}
	}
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

func SyncSlack(ctx context.Context, dir, destination string, bind func(func(Report) bool) Exchange) error {
	s, err := newBridge(ctx)
	if err != nil {
		return err
	}
	if s.team+"-"+s.channel != destination {
		return errors.New("Slack destination changed")
	}
	queue, err := s.pending(dir)
	if err != nil {
		return err
	}
	s.exchange = bind(s.reportEligible)
	return s.sync(ctx, queue)
}
