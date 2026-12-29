package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func operatorLine(t *testing.T, f *publicApprovalFixture) (string, string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := f.child(ctx, "", "get-status", "--oneline")
	var out, diagnostic bytes.Buffer
	command.Stdout, command.Stderr = &out, &diagnostic
	err := command.Run()
	return out.String(), diagnostic.String(), err
}

func statusTree(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		key, _ := filepath.Rel(root, path)
		value := fmt.Sprintf("%s/%d/%d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		if !entry.IsDir() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value += fmt.Sprintf("/%x", sha256.Sum256(raw))
		}
		result[key] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func requireSavedStatusReason(t *testing.T, f *publicApprovalFixture, reason string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := f.child(ctx, "", "get-status").Output()
	if err != nil || !json.Valid(raw) || !strings.Contains(string(raw), reason) {
		t.Fatalf("saved status did not retain %q: %s (%v)", reason, raw, err)
	}
}

func TestStatusOnelineSavedSnapshotCombinedOutput(t *testing.T) {
	root := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f := &publicApprovalFixture{
		t: t, self: self, socket: filepath.Join(root, "never-created.sock"), home: root,
		stateHome: filepath.Join(root, "state"), config: filepath.Join(root, "config", "panepals", "panepals.md"),
	}
	if err := os.Mkdir(filepath.Join(root, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(f.stateRoot(), "%status", fmt.Sprintf("%x", sha256.Sum256([]byte(f.socket))))
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(cacheDir, "status.json")

	now := time.Now().UTC()
	fresh := now.Add(-5 * time.Second).Format(time.RFC3339Nano)
	stale := now.Add(-150 * time.Second).Format(time.RFC3339Nano)
	zero := 0
	capture := &workspace.StatusCapture{
		At: fresh, ChangedAt: &fresh, Fingerprint: "sha256:" + strings.Repeat("0", 64), File: "fixture.json",
	}
	node := &workspace.NodeStatus{
		Node: "worker", UnreadCount: &zero, InboundCount: &zero, OutboundCount: &zero,
		LastCaptureAt: &fresh, LastScreenChangeAt: &fresh,
	}
	snapshot := workspace.ServerStatus{
		Version: 1, StartedAt: now.Add(-10 * time.Minute).Format(time.RFC3339Nano), AsOf: now.Format(time.RFC3339Nano),
		Server:   workspace.StatusServer{Socket: f.socket, CanonicalSocket: f.socket, PID: 12345, Incarnation: "12345:1:1:1:1"},
		Coverage: workspace.StatusCoverage{Enumerated: 1, Captured: 1, Complete: true},
		Sessions: []workspace.StatusSession{{
			ID: "$0", Name: "fixture", Windows: []workspace.StatusWindow{{
				ID: "@0", Name: "fixture", Panes: []workspace.StatusPane{{
					ID: "%16", PID: "12346", Title: "worker", Capture: capture, Status: node,
				}},
			}},
		}},
	}
	healthy, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	nodeReason := "registered configuration changed; a normal operation must verify it again"
	coverageReason := "fixture attribution incomplete"
	snapshot.Coverage = workspace.StatusCoverage{Enumerated: 1, Reused: 1, UnknownNodes: 1, Reason: coverageReason}
	capture.At, capture.ChangedAt = stale, &stale
	node.UnreadCount, node.LastCaptureAt, node.LastScreenChangeAt, node.Reason = nil, &stale, &stale, nodeReason
	partial, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}

	run := func(t *testing.T, args ...string) ([]byte, int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := f.child(ctx, "", args...)
		cmd.Env = append(cmd.Env, "PATH=")
		data, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("%v: %v (%s)", args, ctx.Err(), data)
		}
		if exit, ok := err.(*exec.ExitError); ok {
			return data, exit.ExitCode()
		}
		if err != nil {
			t.Fatalf("%v: %v (%s)", args, err, data)
		}
		return data, 0
	}
	for _, tc := range []struct {
		name, line, failure string
		raw                 []byte
	}{
		{name: "missing", failure: "no such file or directory"},
		{name: "corrupt", raw: []byte("{"), failure: "unexpected end of JSON input"},
		{name: "healthy", raw: healthy, line: "[0]🟢\n"},
		{name: "partial", raw: partial, line: "[0]?\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.raw != nil {
				if err := os.WriteFile(cache, tc.raw, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before := statusTree(t, f.stateRoot())
			data, exit := run(t, "get-status", "--oneline")
			if tc.failure != "" {
				if exit != 1 || !strings.Contains(string(data), "read saved status:") ||
					!strings.Contains(string(data), tc.failure) || !strings.HasSuffix(string(data), "\n") ||
					strings.ContainsAny(strings.TrimSuffix(string(data), "\n"), "\r\n") {
					t.Fatalf("combined %q, exit %d, want one line with %q and exit 1", data, exit, tc.failure)
				}
			} else {
				if exit != 0 || string(data) != tc.line {
					t.Fatalf("combined %q, exit %d, want %q, exit 0", data, exit, tc.line)
				}
				raw, exit := run(t, "get-status")
				if exit != 0 || !bytes.Equal(raw, tc.raw) {
					t.Fatalf("saved status %q, exit %d, want original bytes", raw, exit)
				}
				if tc.name == "partial" && (!strings.Contains(string(raw), nodeReason) || !strings.Contains(string(raw), coverageReason)) {
					t.Fatalf("partial reasons missing from saved status: %s", raw)
				}
			}
			if after := statusTree(t, f.stateRoot()); !reflect.DeepEqual(before, after) {
				t.Fatal("status getter modified the saved state")
			}
		})
	}
	for _, arg := range []struct{ value, reason string }{
		{"--invalid", "flag provided but not defined"},
		{"extra", "takes no positional arguments"},
	} {
		data, exit := run(t, "get-status", "--oneline", arg.value)
		if exit != 1 || !strings.HasPrefix(string(data), "?\n") || !strings.Contains(string(data), arg.reason) {
			t.Fatalf("usage %q: combined %q, exit %d", arg.value, data, exit)
		}
	}
}

func TestStatusOnelineColdPaneCandidatesDoNotInitializeState(t *testing.T) {
	f := newPublicApprovalFixture(t)
	raw, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.config, append([]byte("---\nskill_path: /nonexistent/status-must-not-open-catalogs\n---\n"), raw...), 0o600); err != nil {
		t.Fatal(err)
	}
	line, diagnostic, err := operatorLine(t, f)
	if err == nil || line != "" || !strings.Contains(diagnostic, "read saved status:") || strings.Count(diagnostic, "\n") != 1 {
		t.Fatal(line, diagnostic, err)
	}
	if _, err := os.Stat(f.stateHome); !os.IsNotExist(err) {
		t.Fatal("operator initialized application state", err)
	}
}

func TestStatusOnelineReadsAllSessionsAndWindowsWithoutMutatingMail(t *testing.T) {
	f := newPublicApprovalFixture(t)
	childRoot := filepath.Join(f.home, "child")
	if err := os.Mkdir(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	child := f.tmux("new-session", "-d", "-s", "child", "-c", childRoot, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", child, "-T", "worker")
	other := f.tmux("new-window", "-d", "-t", "work:", "-c", filepath.Join(f.home, "work"), "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.tmux("select-pane", "-t", other, "-T", "other")
	configuration := "## `edges`\n```mermaid\ngraph LR\nworker --- peer\nworker --- other\n```\n"
	if err := os.WriteFile(f.config, []byte(configuration), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := f.run(f.peer, "unread request\n", "send-heredoc", "--to", "worker"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	for _, pane := range []string{other, child} {
		if output, err := f.run(pane, "", "pop"); err != nil || !output.Success {
			t.Fatal(output, err)
		}
	}
	before := statusTree(t, f.stateRoot())
	for range 2 {
		line, diagnostic, err := operatorLine(t, f)
		if err != nil || line != "[0]⬛🖤:⚫ [1]⚫\n" {
			t.Fatal(line, diagnostic, err)
		}
	}
	if after := statusTree(t, f.stateRoot()); !reflect.DeepEqual(before, after) {
		t.Fatal("status refresh changed saved mail, ownership or capture state")
	}
	if err := os.WriteFile(filepath.Join(f.box("worker", "inbox"), "invalid-entry"), []byte("private malformed fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	refreshPublicStatus(t, f)
	line, diagnostic, err := operatorLine(t, f)
	if err != nil || line != "[0]?🖤:⚫ [1]⚫\n" || diagnostic != "" {
		t.Fatal("partial read corrupted another node/session", line, diagnostic, err)
	}
	requireSavedStatusReason(t, f, "unexpected mailbox entry")
}

func TestStatusOnelineRenamedOrReplacedPaneCannotKeepHealthyCounts(t *testing.T) {
	f := newPublicApprovalFixture(t)
	if output, err := f.run(f.peer, "", "pop"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	if output, err := f.run(f.worker, "", "pop"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	f.tmux("select-pane", "-t", f.worker, "-T", "editor")
	refreshPublicStatus(t, f)
	line, diagnostic, err := operatorLine(t, f)
	if err != nil || line != "[0]?⚫\n" || diagnostic != "" {
		t.Fatal(line, diagnostic, err)
	}
	requireSavedStatusReason(t, f, "renamed")
	f.tmux("select-pane", "-t", f.worker, "-T", "worker")
	f.tmux("respawn-pane", "-k", "-t", f.worker, "exec sleep 120")
	refreshPublicStatus(t, f)
	line, diagnostic, err = operatorLine(t, f)
	if err != nil || line != "[0]?⚫\n" {
		t.Fatal("pane replacement reused an old role identity", line, diagnostic, err)
	}
	if output, err := f.run(f.worker, "", "pop"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	line, diagnostic, err = operatorLine(t, f)
	if err != nil || line != "[0]⚫⚫\n" {
		t.Fatal("verified replacement did not retain known mailbox facts with unknown activity", line, diagnostic, err)
	}
}

func TestStatusOnelineActualTmuxStatusJobAndEmojiPresentation(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	f := newPublicApprovalFixture(t)
	wrong := newPublicApprovalFixture(t)
	rebuilt := newRebuiltCLIFixture(t)
	if output, err := f.run(f.peer, "unread request\n", "send-heredoc", "--to", "worker"); err != nil || !output.Success {
		t.Fatal(output, err)
	}
	before := statusTree(t, f.stateRoot())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, python, "scripts/validation/status-oneline-smoke.py",
		"--postman", rebuilt.bin, "--socket", f.socket, "--wrong-socket", wrong.socket,
		"--config", f.config, "--home", f.home, "--state", f.stateHome,
		"--output", filepath.Join(rebuilt.dir, "tmux-status-terminal.log"))
	command.Dir = repositorySource(t)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("real status job: %v\n%s", err, out)
	}
	if after := statusTree(t, f.stateRoot()); !reflect.DeepEqual(before, after) {
		t.Fatal("actual status job mutated mail/capture/binding files")
	}
}

func TestStatusOnelineUnconfiguredSessionsStayVisibleAndConfigIsNotRead(t *testing.T) {
	f := newPublicApprovalFixture(t)
	for _, pane := range []string{f.worker, f.peer} {
		f.tmux("select-pane", "-t", pane, "-T", "unrelated")
	}
	refreshPublicStatus(t, f)
	line, diagnostic, err := operatorLine(t, f)
	if err != nil || line != "[0]\n" || diagnostic != "" {
		t.Fatal(line, diagnostic, err)
	}
	if err := os.Remove(f.config); err != nil {
		t.Fatal(err)
	}
	line, diagnostic, err = operatorLine(t, f)
	if err != nil || line != "[0]\n" || diagnostic != "" {
		t.Fatal(line, diagnostic, err)
	}
}
