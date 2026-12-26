package app

import (
	"context"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/creack/pty"
)

// The fixture owns the pane and exits its own chooser. A real operator
// must establish ownership before touching a blocked recipient.
func TestWorkspacePopAfterTreeMode(t *testing.T) {
	f := newPublicApprovalFixture(t)
	// The chooser needs input from an attached client. A detached
	// send-keys command can leave the pane in tree mode.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client := exec.CommandContext(ctx, "tmux", "-S", f.socket, "attach-session", "-t", "work")
	client.Env = append(os.Environ(), "HOME="+f.home, "TERM=xterm-256color", "TMUX=")
	terminal, err := pty.StartWithSize(client, &pty.Winsize{Rows: 30, Cols: 100})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = terminal.Close()
		_ = client.Wait()
	}()
	go func() { _, _ = io.Copy(io.Discard, terminal) }()
	wait := func(what string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for", what)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	wait("client attachment", func() bool {
		return f.tmux("list-clients", "-F", "#{client_session}") == "work"
	})
	f.tmux("select-pane", "-t", f.worker)
	f.tmux("choose-tree", "-t", f.worker)
	mode := func() string {
		return f.tmux("display-message", "-p", "-t", f.worker, "#{pane_mode}")
	}
	if got := mode(); got != "tree-mode" {
		t.Fatalf("expected chooser, got %q", got)
	}

	body := "verify the submitted revision\n"
	if sent, err := f.run(f.peer, body, "send-heredoc", "--config", f.config, "--to", "worker"); err != nil || !sent.Success {
		t.Fatal(sent, err)
	}
	id := f.sent("peer", body).ID
	for range 2 {
		status, err := f.run(f.worker, "", "get-status", "--config", f.config)
		if err != nil {
			t.Fatal(status, err)
		}
		worker := findStatusPane(t, status.Sessions, f.worker).StatusValue()
		if worker.LastPopAt != nil || worker.UnreadCount == nil || *worker.UnreadCount != 1 {
			t.Fatal("expected one pending request", status, err)
		}
		if got := mode(); got != "tree-mode" {
			t.Fatalf("chooser changed during delivery or inspection: %q", got)
		}
	}

	if _, err := terminal.Write([]byte("q")); err != nil {
		t.Fatal(err)
	}
	wait("chooser exit", func() bool { return mode() == "" })
	claim, err := f.run(f.worker, "", "pop", "--config", f.config)
	if err != nil || !claim.Success || claim.MarkdownPath == nil {
		t.Fatal(claim, err)
	}
	if msg := readProtocolArchive(t, *claim.MarkdownPath); msg.ID != id || msg.Body != body {
		t.Fatal("lost original request", msg)
	}
	empty, err := f.run(f.worker, "", "pop", "--config", f.config)
	if err != nil || !empty.Success || empty.MarkdownPath != nil || empty.Self.UnreadCount == nil || *empty.Self.UnreadCount != 0 {
		t.Fatal("expected no further claims", empty, err)
	}
}
