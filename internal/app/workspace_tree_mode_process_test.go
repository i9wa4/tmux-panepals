package app

import "testing"

// The fixture owns the pane and exits its own chooser. A real operator
// must establish ownership before touching a blocked recipient.
func TestTreeModePreservesPendingRequest(t *testing.T) {
	f := newPublicApprovalFixture(t)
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

	f.tmux("send-keys", "-t", f.worker, "q")
	if got := mode(); got != "" {
		t.Fatalf("chooser still active: %q", got)
	}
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
