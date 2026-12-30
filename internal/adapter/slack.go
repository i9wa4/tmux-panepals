package adapter

import (
	"context"
	"encoding/json"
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

func Slack(ctx context.Context, dir string, run func(string, bool) (bool, error)) error {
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
	pending, err := run(destination, true)
	if err != nil {
		return err
	}
	s.client.CloseIdleConnections()
	debug.FreeOSMemory()
	var dirty atomic.Bool
	s.dirty = &dirty
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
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
	nextHistory := time.Now().Add(time.Minute)
	nextRecovery := time.Now().Add(10 * time.Minute)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			stamp, ok := mailStamp(root)
			received := dirty.Swap(false)
			active := received || pending || !ok || stamp != previousStamp || now.After(nextRecovery)
			if !active && now.Before(nextHistory) {
				continue
			}
			previousStamp = stamp
			more, err := run(destination, active)
			if received {
				// The handoff is durable. Scavenge once per burst, never on idle ticks.
				debug.FreeOSMemory()
			}
			pending = more || err != nil
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("Slack sync: %v", err)
				}
				continue
			}
			if active {
				nextRecovery = now.Add(10 * time.Minute)
			}
			if now.After(nextHistory) {
				nextHistory = now.Add(time.Minute)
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
		if json.Unmarshal(raw, &e) != nil {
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

func SyncSlack(ctx context.Context, dir, destination string, bind func(func(string) bool) Exchange) error {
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
	s.exchange = bind(func(name string) bool { return s.thread(name) != "" })
	return s.sync(ctx, queue)
}
