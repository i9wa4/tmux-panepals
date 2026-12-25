package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNamedPeerAmbiguityListsOwnedCandidates(t *testing.T) {
	f := newTmuxFixture(t)
	ctx := context.Background()
	childRoot := filepath.Join(f.home, "child")
	if err := os.Mkdir(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	first := f.run(t, "new-session", "-d", "-s", "child", "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	second := f.run(t, "split-window", "-d", "-t", first, "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	for _, pane := range []string{first, second} {
		f.run(t, "select-pane", "-t", pane, "-T", "worker")
	}
	find := func(role string) (NamedRuntime, error) {
		return f.adapter().FindNamedPeer(ctx, "child", role)
	}
	assertCandidates := func(panes ...string) {
		t.Helper()
		peer, err := find("worker")
		if err == nil || peer.tmux.Pane != "" {
			t.Fatalf("ambiguous lookup selected a pane: peer=%+v err=%v", peer, err)
		}
		text := err.Error()
		if !strings.HasPrefix(text, "ambiguous peer role binding") {
			t.Fatalf("wrong ambiguity error: %q", text)
		}
		last := -1
		for _, pane := range panes {
			location := f.run(t, "display-message", "-p", "-t", pane, "#{session_name}:#{window_index}.#{pane_index}")
			line := "\"" + location + "\" \"" + pane + "\" title=\"worker\""
			at := strings.Index(text, line)
			if at <= last || !strings.Contains(text, "tmux -S "+shellQuote(f.socket)+" select-pane -t '"+pane+"' -T 'unique-title'") {
				t.Fatalf("missing or unordered candidate %q with repair in %q", line, text)
			}
			last = at
		}
		if count := strings.Count(text, "title=\"worker\""); count != len(panes) {
			t.Fatalf("listed %d candidates, want %d: %q", count, len(panes), text)
		}
		if got, again := find("worker"); again == nil || again.Error() != text || got.tmux.Pane != "" {
			t.Fatalf("unstable ambiguity: peer=%+v err=%v want=%q", got, again, text)
		}
	}
	assertCandidates(first, second)

	third := f.run(t, "new-window", "-d", "-t", "child", "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", third, "-T", "worker")
	control := f.run(t, "split-window", "-d", "-t", third, "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", control, "-T", "unrelated\t\x1btitle\n")
	assertCandidates(first, second, third)
	f.run(t, "select-pane", "-t", control, "-T", "unrelated\x1btitle")

	f.run(t, "select-pane", "-t", second, "-T", "other-second")
	f.run(t, "select-pane", "-t", third, "-T", "other-third")
	peer, err := find("worker")
	if err != nil || peer.tmux.Pane != first {
		t.Fatalf("lookup did not recover after owned fixture retitling: peer=%+v err=%v", peer, err)
	}
	if _, err := find("approver"); err == nil || err.Error() != "peer interface role is absent" {
		t.Fatalf("missing role: %v", err)
	}
	f.run(t, "kill-pane", "-t", first)
	if _, err := find("worker"); err == nil || err.Error() != "peer interface role is absent" {
		t.Fatalf("dead role: %v", err)
	}
	if _, err := f.adapter().FindNamedPeer(ctx, "missing", "worker"); err == nil || errors.Is(err, ErrUnknown) ||
		strings.Contains(err.Error(), "ambiguous peer role binding") {
		t.Fatalf("missing session: %v", err)
	}
}

func TestAmbiguousPeerRoleBindingEscapesUntrustedMetadata(t *testing.T) {
	socket := "/tmp/owned fixture's/s"
	session := "peer\x1b\t\n'$(not-a-command)"
	candidates := []namedPeerPane{
		{id: "%123", title: "valid\x1b\r\ntitle", window: 10, pane: 1},
		{id: "%4\t\n'$(not-a-command)", title: "other\x1b\ttitle", window: 2, pane: 3},
	}
	text := ambiguousPeerRoleBinding(socket, session, candidates).Error()
	first := strconv.Quote(session+":2.3") + " " + strconv.Quote(candidates[0].id) + " title=" + strconv.Quote(candidates[0].title)
	second := strconv.Quote(session+":10.1") + " \"%123\" title=" + strconv.Quote("valid\x1b\r\ntitle")
	if strings.Index(text, first) < 0 || strings.Index(text, second) <= strings.Index(text, first) ||
		strings.ContainsAny(text, "\x1b\r\t") || strings.Count(text, "\n") != 4 {
		t.Fatalf("candidate metadata was unescaped or unsorted: %q", text)
	}
	if strings.Count(text, "tmux -S ") != 1 || !strings.Contains(text, "\n    tmux -S '/tmp/owned fixture'\"'\"'s/s' select-pane -t '%123' -T 'unique-title'\n") {
		t.Fatalf("repair suggestion used unvalidated metadata: %q", text)
	}
	if unsafe := ambiguousPeerRoleBinding("/tmp/unsafe\x1b/s", session, candidates).Error(); strings.Contains(unsafe, "tmux -S") || strings.ContainsRune(unsafe, '\x1b') {
		t.Fatalf("repair example exposed a non-printable socket: %q", unsafe)
	}
}
