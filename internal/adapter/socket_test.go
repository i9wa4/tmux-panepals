package adapter

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSocketAcknowledgesQueuedEvent(t *testing.T) {
	testSocketAdmission(t, false)
}

func TestSocketDoesNotAcknowledgeFailedAdmission(t *testing.T) {
	testSocketAdmission(t, true)
}

func testSocketAdmission(t *testing.T, failAdmission bool) {
	t.Helper()
	queue := t.TempDir()
	if failAdmission {
		queue = filepath.Join(queue, "missing")
	}
	result := make(chan error, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var upgrader websocket.Upgrader
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			result <- err
			return
		}
		defer func() { _ = c.Close() }()
		if err = c.WriteMessage(websocket.TextMessage, []byte(`{"type":"events_api","envelope_id":"event-a","payload":{"api_app_id":"A1234","team_id":"T1","event":{"type":"app_mention","channel":"C1234","text":"<@U1> hello","user":"U2","ts":"1700000001.000001"}}}`)); err != nil {
			result <- err
			return
		}
		var ack map[string]string
		err = c.ReadJSON(&ack)
		if failAdmission {
			if err == nil {
				result <- fmt.Errorf("received acknowledgment despite failed queue admission")
			} else {
				result <- nil
			}
			return
		}
		if err != nil {
			result <- err
			return
		}
		entries, err := os.ReadDir(queue)
		if err != nil || len(entries) != 1 || ack["envelope_id"] != "event-a" {
			result <- fmt.Errorf("queue %v ack %v: %v", entries, ack, err)
			return
		}
		result <- c.WriteJSON(map[string]string{"type": "disconnect"})
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	old := websocket.DefaultDialer
	websocket.DefaultDialer = &websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	defer func() { websocket.DefaultDialer = old }()
	s := slackBridge{app: "A1234", team: "T1", channel: "C1234", self: "U1", client: &http.Client{Transport: slackTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/apps.connections.open" {
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"ok":true,"url":"%s"}`, "wss"+strings.TrimPrefix(server.URL, "https"))))}, nil
	})}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.socket(ctx, "test", queue); (err != nil) != failAdmission {
		t.Fatalf("unexpected admission result: %v", err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func TestSocketAndSyncContinueDuringHeartbeatCollection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	collecting := make(chan struct{})
	reaped := make(chan struct{})
	acknowledged := make(chan error, 1)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "panepals-fixture")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", executable, "../../cmd/panepals")
	build.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build real collector entrypoint: %v %s", err, out)
	}
	heartbeatPath := filepath.Join(root, "HEARTBEAT.md")
	if err := os.WriteFile(heartbeatPath, []byte("---\ninterval: 1ms\ncommands: [hold-a, hold-b, hold-c, hold-d]\n---\n\nheld collector\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hold-a", "hold-b", "hold-c", "hold-d"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\nprintf started > collector-running\nexec /bin/sleep 3.5\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	queue := filepath.Join(root, "queue")
	binding := strings.Repeat("b", 64)
	due := time.Now()
	occurrence, file, err := BeginHeartbeatOccurrence(root, binding, due)
	if err != nil {
		t.Fatal(err)
	}
	captureErr := SealHeartbeatCapture(file, occurrence, "eligible while retaining history")
	if err := file.Close(); captureErr != nil || err != nil {
		t.Fatalf("prepare eligible heartbeat: %v %v", captureErr, err)
	}
	terminal := filepath.Join(root, ".heartbeat", "terminal")
	for i := range 256 {
		if err := os.MkdirAll(filepath.Join(terminal, fmt.Sprint(i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var connections atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var upgrader websocket.Upgrader
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			acknowledged <- err
			return
		}
		defer func() { _ = c.Close() }()
		connection := connections.Add(1)
		select {
		case <-collecting:
		case <-ctx.Done():
			return
		}
		if connection == 1 {
			if err := c.WriteJSON(map[string]string{"type": "disconnect"}); err != nil {
				acknowledged <- err
			}
			return
		}
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		err = c.WriteMessage(websocket.TextMessage, []byte("{\"type\":\"events_api\",\"envelope_id\":\"while-held\",\"payload\":{\"api_app_id\":\"A1234\",\"team_id\":\"T1\",\"event\":{\"type\":\"app_mention\",\"channel\":\"C1234\",\"text\":\"<@U1> hello\",\"user\":\"U2\",\"ts\":\"1700000001.000001\"}}}"))
		if err == nil {
			var ack map[string]string
			err = c.ReadJSON(&ack)
			if err == nil && ack["envelope_id"] != "while-held" {
				err = fmt.Errorf("unexpected Socket Mode acknowledgment: %v", ack)
			}
		}
		acknowledged <- err
		<-ctx.Done()
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	const endpoint = "https://hooks.slack.com/services/FakeTeam/FakeBot/FakeSecret"
	oldDialer, oldTransport := websocket.DefaultDialer, http.DefaultTransport
	websocket.DefaultDialer = &websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	http.DefaultTransport = slackTransport(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.String() {
		case "https://slack.com/api/auth.test":
			body = "{\"ok\":true,\"url\":\"https://example.slack.com/\",\"user_id\":\"U1\",\"team_id\":\"T1\",\"bot_id\":\"B1\"}"
		case "https://slack.com/api/apps.connections.open":
			body = fmt.Sprintf("{\"ok\":true,\"url\":%q}", "wss"+strings.TrimPrefix(server.URL, "https"))
		case endpoint:
			raw, err := io.ReadAll(req.Body)
			if err != nil || req.Method != http.MethodPost || !strings.Contains(string(raw), "\"text\":\"ordinary report\"") {
				return nil, fmt.Errorf("unexpected fixture webhook: %q %v", raw, err)
			}
			body = "ok"
		default:
			return nil, fmt.Errorf("unexpected fixture request: %s", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	defer func() { websocket.DefaultDialer, http.DefaultTransport = oldDialer, oldTransport }()
	t.Setenv("SLACK_APP_ID", "A1234")
	t.Setenv("SLACK_APP_TOKEN", "xapp-synthetic")
	t.Setenv("SLACK_BOT_TOKEN", "xoxb-synthetic")
	t.Setenv("SLACK_CHANNEL_ID", "C1234")
	synced := make(chan struct{}, 1)
	var starts atomic.Int32
	driver := HeartbeatDriver{Path: heartbeatPath, Start: func(ctx context.Context, _ string, due time.Time, interval time.Duration) (<-chan error, error) {
		if starts.Add(1) != 1 {
			return nil, errors.New("duplicate scheduler start during reconnect")
		}
		o, file, err := BeginHeartbeatOccurrence(root, binding, due)
		if err != nil {
			return nil, err
		}
		defer func() { _ = file.Close() }()
		request, err := json.Marshal(struct {
			Path       string
			Interval   time.Duration
			Occurrence HeartbeatOccurrence
		}{heartbeatPath, interval, o})
		if err != nil {
			return nil, err
		}
		worker := exec.CommandContext(ctx, executable, "adapter", "slack")
		worker.Env = append(HeartbeatWorkerEnvironment(), "PANEPALS_SLACK_PASS=heartbeat-collector")
		worker.Stdin = bytes.NewReader(request)
		worker.Stderr = os.Stderr
		worker.ExtraFiles = []*os.File{file}
		worker.Cancel = func() error { return worker.Process.Signal(syscall.SIGTERM) }
		worker.WaitDelay = 3 * time.Second
		if err := worker.Start(); err != nil {
			return nil, err
		}
		done := make(chan error, 1)
		go func() {
			err := worker.Wait()
			close(reaped)
			done <- err
		}()
		go func() {
			for ctx.Err() == nil {
				if _, err := os.Stat(filepath.Join(root, "collector-running")); err == nil {
					close(collecting)
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		return done, nil
	}}
	done := make(chan error, 1)
	go func() {
		done <- Slack(ctx, queue, driver, func(string) (AdapterPass, error) {
			entries, _ := os.ReadDir(filepath.Join(queue, "mentions-v1", "A1234-T1-C1234"))
			if len(entries) > 0 {
				capture, err := NextHeartbeatCapture(ctx, root, binding)
				if err != nil || capture == nil || capture.Occurrence != occurrence {
					return AdapterPass{}, fmt.Errorf("eligible heartbeat not found with retained history: %v", err)
				}
				if err := postSlackWebhook(ctx, http.DefaultTransport, endpoint, "ordinary report"); err != nil {
					return AdapterPass{}, err
				}
				select {
				case synced <- struct{}{}:
				default:
				}
			}
			return AdapterPass{HeartbeatInterval: time.Millisecond}, nil
		})
	}()
	t.Cleanup(func() { cancel() })
	select {
	case err := <-acknowledged:
		if err != nil {
			cancel()
			<-done //nolint:errcheck // Join the adapter after cancellation. The acknowledgment error is reported below.
			t.Fatal(err)
		}
	case err := <-done:
		cancel()
		t.Fatalf("adapter exited before Socket Mode acknowledgment: %v", err)
	case <-ctx.Done():
		<-done //nolint:errcheck // Join the adapter after the context expires. Report the acknowledgment timeout below.
		t.Fatal("timed out waiting for Socket Mode acknowledgment")
	}
	select {
	case <-synced:
	case <-ctx.Done():
		<-done //nolint:errcheck // Join the adapter after the context expires. Report the sync and webhook timeout below.
		t.Fatal("timed out waiting for ordinary sync and webhook post while collection was held")
	}
	if connections.Load() != 2 || starts.Load() != 1 {
		t.Fatalf("expected one reconnect and collector, got %d connections and %d starts", connections.Load(), starts.Load())
	}
	select {
	case <-reaped:
		t.Fatal("collector exited before the ordinary sync")
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-reaped
}
