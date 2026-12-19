package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestDaemonPublicChildStreamsAndExit(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	f.tmux("select-pane", "-t", f.peer, "-T", "messenger")
	dir := t.TempDir()
	child := filepath.Join(dir, "panepals")
	script := "#!/bin/sh\nprintf 'out<>$\\n'\nprintf 'err\\r\\n' >&2\nexit 7\n"
	if err := os.WriteFile(child, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PANEPALS_CONFIG", "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "heartbeat", "--to", "coordinator")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("exit=%v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	startup := "panepals daemon: startup caller messenger pane " + f.peer + "\n"
	if stdout.String() != "out<>$\n" || !strings.HasPrefix(stderr.String(), startup) || strings.TrimPrefix(stderr.String(), startup) != "err\r\n" {
		t.Fatalf("child streams changed: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestHeartbeatPublicVerifiedCaller(t *testing.T) {
	f := newPublicApprovalFixture(t)
	t.Setenv("PANEPALS_CONFIG", "")
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	f.tmux("select-pane", "-t", f.peer, "-T", "messenger")
	if got, err := f.run(f.peer, "", "heartbeat"); err == nil || !strings.Contains(got.Reason, "panepals heartbeat --from heartbeat --to coordinator") {
		t.Fatalf("heartbeat without explicit target: %+v, %v", got, err)
	}
	if got, err := f.run(f.worker, "", "heartbeat", "--from", "heartbeat", "--to", "messenger"); err == nil || !strings.Contains(got.Reason, "configured interface_node") {
		t.Fatalf("other role impersonated heartbeat: %+v, %v", got, err)
	}
	if got, err := f.run(f.peer, "", "heartbeat", "--from", "heartbeat", "--to", "messenger"); err == nil || !strings.Contains(got.Reason, "configured interface_node") {
		t.Fatalf("heartbeat to non-interface: %+v, %v", got, err)
	}
	if got, err := f.run(f.peer, "check Backlog", "heartbeat", "--from", "heartbeat", "--to", "coordinator"); err != nil || !got.Success || got.Notification == nil || got.Notification.Status == "unavailable" {
		t.Fatalf("heartbeat from verified caller failed: %+v, %v", got, err)
	}
	checkDelivery := func(body string) {
		t.Helper()
		got, err := f.run(f.worker, "", "pop")
		if err != nil || got.MarkdownPath == nil || got.Self.InboundCount == nil || *got.Self.InboundCount != 0 {
			t.Fatalf("heartbeat missing or created a reply obligation: %+v, %v", got, err)
		}
		archive, err := os.ReadFile(*got.MarkdownPath)
		if err != nil {
			t.Fatal(err)
		}
		header, _, _ := strings.Cut(string(archive), "\n")
		var msg workspace.Message
		if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(header, "<!-- postman "), " -->")), &msg); err != nil {
			t.Fatal(err)
		}
		if msg.From != "heartbeat" || msg.To != "coordinator" || msg.NeedsReply || !strings.HasSuffix(strings.TrimSpace(string(archive)), body) {
			t.Fatalf("wrong heartbeat message: %s", archive)
		}
	}
	checkDelivery("check Backlog")
	for i := 0; i < 2; i++ {
		pane := f.tmux("new-window", "-d", "-t", "work", "-c", filepath.Join(f.home, "work"), "-P", "-F", "#{pane_id}", "exec sleep 120")
		f.tmux("select-pane", "-t", pane, "-T", "heartbeat")
	}
	if got, err := f.run(f.peer, "multiple titles", "heartbeat", "--from", "heartbeat", "--to", "coordinator"); err != nil || !got.Success {
		t.Fatalf("multiple titled panes blocked verified caller: %+v, %v", got, err)
	}
	checkDelivery("multiple titles")
	for _, args := range [][]string{
		{"--to", "coordinator"},
		{"--from", "", "--to", "coordinator"},
		{"--from", "messenger", "--to", "coordinator"},
		{"--from", "heartbeat", "--to", ""},
	} {
		if got, err := f.run(f.peer, "", append([]string{"heartbeat"}, args...)...); err == nil || got.Success {
			t.Fatalf("invalid heartbeat args %q accepted: %+v, %v", args, got, err)
		}
	}
	foreign := f.tmux("new-window", "-d", "-t", "work", "-c", f.home, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", foreign, "-T", "messenger")
	if got, err := f.run(foreign, "", "heartbeat", "--from", "heartbeat", "--to", "coordinator"); err == nil || got.Success {
		t.Fatalf("cross-workspace caller accepted: %+v, %v", got, err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "panepals heartbeat --from heartbeat --to coordinator"},
		{[]string{"--from", "heartbeat", "--to", "messenger"}, "configured interface_node"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		args := append([]string{"daemon", "--", "heartbeat"}, tc.args...)
		out, err := f.child(ctx, f.peer, args...).CombinedOutput()
		cancel()
		if err == nil || !strings.Contains(string(out), tc.want) || strings.Contains(string(out), "startup caller") {
			t.Fatalf("daemon validation %v: %v, %s", args, err, out)
		}
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PANE_TEST_CLI", f.self)
	t.Setenv("PANE_TEST_TICK", filepath.Join(dir, "tick"))
	script := `#!/bin/sh
set -eu
[ "$#" -eq 5 ] && [ "$1 $2 $3 $4 $5" = 'heartbeat --from heartbeat --to coordinator' ]
[ ! -f "$PANE_TEST_TICK" ] || exit 7
: > "$PANE_TEST_TICK"
POSTMAN_TEST_PUBLIC_ARGS='["heartbeat","--from","heartbeat","--to","coordinator"]' exec "$PANE_TEST_CLI" -test.run='^TestIssue937PublicCLIChild$'
`
	if err := os.WriteFile(filepath.Join(dir, "panepals"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "heartbeat", "--to", "coordinator")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 || !strings.Contains(string(out), "startup caller messenger pane "+f.peer) {
		t.Fatalf("daemon heartbeat failed: %v, %s", err, out)
	}
	checkDelivery("Record what moved, who owns the remaining actions and when they are due, and any blocker that needs a decision in Backlog.md.")
	parallelScript := `#!/bin/sh
POSTMAN_TEST_PUBLIC_ARGS='["heartbeat","--from","heartbeat","--to","coordinator"]' "$PANE_TEST_CLI" -test.run='^TestIssue937PublicCLIChild$' || exit $?
exit 7
`
	if err := os.WriteFile(filepath.Join(dir, "panepals"), []byte(parallelScript), 0o700); err != nil {
		t.Fatal(err)
	}
	first := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "heartbeat", "--to", "coordinator")
	second := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat", "--from", "heartbeat", "--to", "coordinator")
	results := make(chan error, 2)
	go func() { _, err := first.CombinedOutput(); results <- err }()
	go func() { _, err := second.CombinedOutput(); results <- err }()
	for i := 0; i < 2; i++ {
		var exit *exec.ExitError
		if err := <-results; !errors.As(err, &exit) || exit.ExitCode() != 7 {
			t.Fatalf("concurrent daemon %d: %v", i, err)
		}
		checkDelivery("Record what moved, who owns the remaining actions and when they are due, and any blocker that needs a decision in Backlog.md.")
	}
}
