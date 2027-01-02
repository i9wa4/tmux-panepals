package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type tmuxFixture struct {
	socket string
	home   string
	repo   string
	pane   string
}

func newTmuxFixture(t *testing.T) tmuxFixture {
	return newTmuxFixtureWithProcessWait(t, false)
}

func newTmuxFixtureWithProcessWait(t *testing.T, waitForExit bool) tmuxFixture {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	// Keep the Unix socket below macOS's path-length limit. This server has a
	// unique private socket and contains only owned sleep fixtures, no models.
	dir, err := os.MkdirTemp("/tmp", "pm937-")
	if err != nil {
		t.Fatal(err)
	}
	f := tmuxFixture{socket: filepath.Join(dir, "s"), home: t.TempDir()}
	// Interactive shell fixtures must not load the caller's Zsh/Readline
	// configuration or append to its history when running locally.
	for key, value := range map[string]string{"HOME": f.home, "ZDOTDIR": f.home, "XDG_CONFIG_HOME": filepath.Join(f.home, "config"), "XDG_DATA_HOME": filepath.Join(f.home, "data"), "XDG_CACHE_HOME": filepath.Join(f.home, "cache"), "BASH_ENV": "", "ENV": "", "HISTFILE": filepath.Join(f.home, "history"), "INPUTRC": filepath.Join(f.home, "inputrc")} {
		t.Setenv(key, value)
	}
	// The fixture home has no shell startup files. An interactive Zsh then stops
	// at its new-user wizard (zsh-newuser-install) and waits for a key, so a
	// launched pane command never runs. An empty startup file suppresses it.
	if err := os.WriteFile(filepath.Join(f.home, ".zshenv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.repo = filepath.Join(f.home, "repo")
	t.Cleanup(func() {
		if waitForExit {
			f.shutdownAndWait(t)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, _ = tmuxOutput(ctx, f.socket, "kill-server")
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	if err := os.Mkdir(f.repo, 0o700); err != nil {
		t.Fatal(err)
	}
	f.pane = f.run(t, "-f", "/dev/null", "new-session", "-d", "-s", "one",
		"-c", f.repo, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", f.pane, "-T", "worker")
	t.Logf("owned fixture identity: %q", f.run(t, "display-message", "-p", "-t", f.pane,
		"#{socket_path}\t#{pid}\t#{start_time}\t#{session_id}\t#{pane_id}\t#{session_path}\t#{pane_dead}"))
	return f
}

func (f tmuxFixture) shutdownAndWait(t *testing.T) {
	t.Helper()
	// This socket belongs to the fixture. Record its server and remaining
	// pane processes before shutdown so cleanup never scans other processes.
	discovery, cancelDiscovery := context.WithTimeout(context.Background(), 2*time.Second)
	listing, listErr := tmuxOutput(discovery, f.socket,
		"display-message", "-p", "#{pid}", ";", "list-panes", "-a", "-F", "#{pane_pid}")
	cancelDiscovery()
	// Discovery can time out. Give the owned server shutdown its own budget.
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Second)
	_, killErr := tmuxOutput(shutdown, f.socket, "kill-server")
	cancelShutdown()
	if listErr != nil || killErr != nil {
		t.Errorf("shut down owned tmux fixture: identify processes: %v, kill-server: %v", listErr, killErr)
		return
	}
	ids := strings.Fields(listing)
	if len(ids) < 2 {
		t.Errorf("expected a server and remaining pane processes on the fixture socket")
		return
	}
	pids := make([]int, 0, len(ids))
	for _, id := range ids {
		pid, err := strconv.Atoi(id)
		if err != nil || pid <= 1 {
			t.Errorf("invalid owned tmux fixture process ID %q", id)
			return
		}
		pids = append(pids, pid)
	}

	// A shell can still write history after kill-server returns. Wait for
	// the fixture processes to exit before Go removes the temporary home.
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		remaining := 0
		for _, pid := range pids {
			switch processLiveness(pid) {
			case Alive:
				remaining++
			case Unknown:
				t.Errorf("could not observe exit of owned tmux fixture process %d", pid)
				return
			}
		}
		if remaining == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			t.Errorf("%d owned tmux fixture processes did not exit after shutdown", remaining)
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f tmuxFixture) run(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := tmuxOutput(ctx, f.socket, args...)
	if err != nil {
		t.Fatalf("owned tmux fixture %v: %v", args, err)
	}
	return strings.TrimSpace(out)
}

func (f tmuxFixture) adapter() Tmux {
	return Tmux{Socket: f.socket, Pane: f.pane, Home: f.home, Roles: []string{"worker", "approver"}}
}

func TestTmuxSendLeavesPendingRecipientInputUntouched(t *testing.T) {
	f := newTmuxFixture(t)
	peer := f.run(t, "new-window", "-d", "-t", "one", "-n", "peer", "-c", f.repo,
		"-P", "-F", "#{pane_id}", "exec env PS1='fixture-ready> ' sh -i")
	f.run(t, "select-pane", "-t", peer, "-T", "peer")
	f.run(t, "resize-window", "-t", "one", "-x", "200")
	deadline := time.Now().Add(2 * time.Second)
	var before string
	for time.Now().Before(deadline) {
		before = f.run(t, "capture-pane", "-p", "-t", peer)
		if strings.Contains(before, "fixture-ready>") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(before, "fixture-ready>") {
		t.Fatal("owned recipient fixture shell never became ready", before)
	}
	adapter := f.adapter()
	adapter.Roles = []string{"worker", "peer"}
	marker := filepath.Join(filepath.Dir(f.socket), "submitted")
	pending := "touch " + marker + "; :"
	if strings.Contains("touch "+marker, pending) {
		t.Fatal("pending-input fixture has no non-prefix completion marker")
	}
	f.run(t, "send-keys", "-l", "-t", peer, pending)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		before = f.run(t, "capture-pane", "-p", "-t", peer)
		if strings.Contains(before, pending) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(before, pending) {
		t.Fatal("owned recipient fixture never showed pending input")
	}
	m := mailFixture(t)
	sent, err := m.Send(context.Background(), adapter, "peer", "body", "", false)
	if err != nil {
		t.Fatal(err)
	}
	notice := m.Store.NotifyCommittedAfterCommit(context.Background(), adapter, adapter, sent)
	if notice.Status != "unavailable" {
		t.Fatalf("shell input was not rejected: %+v", notice)
	}
	after := f.run(t, "capture-pane", "-p", "-t", peer)
	if after != before {
		t.Fatalf("ordinary send changed pending recipient input: before %q, after %q", before, after)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ordinary send submitted pending command: %v", err)
	}
	if _, err := os.Stat(mailPath(m, "peer", "inbox", sent.ID)); err != nil {
		t.Fatalf("safe notification lost committed mail: %v", err)
	}
}

func TestTmuxSnapshotUsesNativeIdentityAndAgentPaneDirectory(t *testing.T) {
	f := newTmuxFixture(t)
	adapter := f.adapter()
	first, err := adapter.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.Root != "~/repo" || first.Caller.Role != "worker" ||
		first.Caller.Owner.Pane != f.pane || len(first.Bindings) != 1 {
		t.Fatalf("unexpected snapshot: %#v", first)
	}
	if !filepath.IsAbs(first.Caller.Owner.Server) ||
		len(strings.Split(first.Caller.Owner.Incarnation, ":")) != 5 {
		t.Fatalf("missing server incarnation: %#v", first.Caller.Owner)
	}
	other := filepath.Join(f.home, "elsewhere")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	f.run(t, "respawn-pane", "-k", "-t", f.pane, "-c", other, "exec sleep 120")
	if path := f.run(t, "display-message", "-p", "-t", f.pane, "#{pane_current_path}"); path == f.repo {
		t.Fatal("fixture did not change pane directory")
	}
	second, err := adapter.Snapshot(context.Background())
	if err != nil || second.Root != "~/elsewhere" || second.Caller.Role != first.Caller.Role || second.Caller.Owner != first.Caller.Owner || second.Caller.PanePID == first.Caller.PanePID {
		t.Fatalf("replacement agent did not select its native directory: %#v %v", second, err)
	}
	adapter.Home = t.TempDir()
	if _, err := adapter.Snapshot(context.Background()); err == nil {
		t.Fatal("outside-HOME pane directory accepted")
	}
}

func TestNamedRuntimeRejectsRespawnWithSamePaneAndTitle(t *testing.T) {
	f := newTmuxFixture(t)
	adapter := f.adapter()
	named, err := adapter.NamedCaller(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f.run(t, "respawn-pane", "-k", "-t", f.pane, "exec sleep 120")
	f.run(t, "select-pane", "-t", f.pane, "-T", "worker")
	if _, err := named.Snapshot(context.Background()); !errors.Is(err, ErrUnknown) {
		t.Fatal("old selected caller accepted replacement", err)
	}
	if _, err := adapter.NamedCaller(context.Background()); err != nil {
		t.Fatal("fresh caller could not bind replacement", err)
	}
}

func TestTmuxNamedPeerRequiresLiveIndependentSessionAndRole(t *testing.T) {
	f := newTmuxFixture(t)
	childRoot := filepath.Join(f.home, "child")
	if err := os.Mkdir(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	childPane := f.run(t, "new-session", "-d", "-s", "child", "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", childPane, "-T", "worker")
	adapter := f.adapter()
	parent, err := adapter.NamedCaller(context.Background())
	if err != nil || parent.Name() != "one" {
		t.Fatalf("named caller: %+v %v", parent, err)
	}
	child, err := adapter.FindNamedPeer(context.Background(), "child", "worker")
	if err != nil || child.Name() != "child" {
		t.Fatalf("named peer: %+v %v", child, err)
	}
	parentSnapshot, err := parent.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	childSnapshot, err := child.Snapshot(context.Background())
	if err != nil || childSnapshot.Root != "~/child" ||
		childSnapshot.Caller.Owner.Session == parentSnapshot.Caller.Owner.Session ||
		childSnapshot.Caller.Owner.Incarnation != parentSnapshot.Caller.Owner.Incarnation {
		t.Fatalf("independent peer identity: %+v %v", childSnapshot, err)
	}
	if _, err := adapter.FindNamedPeer(context.Background(), "one", "worker"); err == nil || errors.Is(err, ErrNamedPeerSessionAbsent) {
		t.Fatalf("caller session lookup should fail as a present session: %v", err)
	}
	if _, err := adapter.FindNamedPeer(context.Background(), "child", "approver"); err == nil || errors.Is(err, ErrNamedPeerSessionAbsent) {
		t.Fatalf("missing peer role lookup should fail as a present session: %v", err)
	}
	f.run(t, "rename-session", "-t", "child", "renamed")
	if _, err := child.Snapshot(context.Background()); !errors.Is(err, ErrUnknown) {
		t.Fatalf("renamed peer still authorized: %v", err)
	}
	if _, err := adapter.FindNamedPeer(context.Background(), "child", "worker"); !errors.Is(err, ErrNamedPeerSessionAbsent) {
		t.Fatalf("renamed peer's old name should be absent: %v", err)
	}
}

func TestTmuxCrossSessionMailSendPopReplyAndState(t *testing.T) {
	f := newTmuxFixture(t)
	childRoot := filepath.Join(f.home, "child")
	if err := os.Mkdir(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	childPane := f.run(t, "new-session", "-d", "-s", "child", "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", childPane, "-T", "worker")
	ctx := context.Background()
	adapter := f.adapter()
	parent, err := adapter.NamedCaller(ctx)
	if err != nil {
		t.Fatal(err)
	}
	child, err := adapter.FindNamedPeer(ctx, "child", "worker")
	if err != nil {
		t.Fatal(err)
	}
	m := Mail{Store: Store{StateRoot: filepath.Join(f.home, "state")}}
	request, err := m.SendCrossWithReply(ctx, parent, child, "question", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if request.FromSession != "one" || request.ToSession != "child" ||
		request.From != "worker" || request.To != "worker" || !request.NeedsReply {
		t.Fatalf("wrong cross-session request identity: %+v", request)
	}
	parentState := stateForTest(ctx, m, parent)
	childState := stateForTest(ctx, m, child)
	if !parentState.Known || len(parentState.Outbound) != 1 || parentState.Outbound[0].Peer != "child:worker" ||
		!childState.Known || childState.Unread == nil || *childState.Unread != 1 ||
		len(childState.Inbound) != 1 || childState.Inbound[0].Peer != "one:worker" {
		t.Fatalf("cross-session request state: parent=%+v child=%+v", parentState, childState)
	}
	claimed, err := m.Claim(ctx, child, request.ID)
	if err != nil || claimed == nil || !sameMessage(claimed.Message, request) {
		t.Fatalf("child POP: %+v %v", claimed, err)
	}
	if _, err := os.Stat(claimed.Path); err != nil {
		t.Fatalf("child read archive absent: %v", err)
	}
	childState = stateForTest(ctx, m, child)
	if !childState.Known || len(childState.Inbound) != 1 || !childState.Inbound[0].Claimed {
		t.Fatalf("child claimed obligation: %+v", childState)
	}
	reply, err := m.SendCrossWithReply(ctx, child, parent, "answer", request.ID, request.InputRequestID, false)
	if err != nil {
		t.Fatal(err)
	}
	if !exactAnswer(request, reply) || reply.FromSession != "child" || reply.ToSession != "one" {
		t.Fatalf("cross-session reply correlation: %+v", reply)
	}
	parentState = stateForTest(ctx, m, parent)
	childState = stateForTest(ctx, m, child)
	if !parentState.Known || parentState.Unread == nil || *parentState.Unread != 1 ||
		len(parentState.Outbound) != 0 || !childState.Known || len(childState.Inbound) != 0 {
		t.Fatalf("cross-session reply state: parent=%+v child=%+v", parentState, childState)
	}
	answer, err := m.Claim(ctx, parent, reply.ID)
	if err != nil || answer == nil || !sameMessage(answer.Message, reply) {
		t.Fatalf("parent POP: %+v %v", answer, err)
	}
	for _, item := range []struct {
		root string
		id   string
	}{
		{parentState.Workspace, request.ID},
		{childState.Workspace, reply.ID},
	} {
		name, err := Name(item.root)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(m.Store.StateRoot, name, "agents", "worker", "sent", item.id+".md")
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("sender sent copy %s: %v", path, err)
		}
	}
}

func TestTmuxCrossSessionRecoveryAfterRecipientClaim(t *testing.T) {
	f := newTmuxFixture(t)
	childRoot := filepath.Join(f.home, "child")
	if err := os.Mkdir(childRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	childPane := f.run(t, "new-session", "-d", "-s", "child", "-c", childRoot,
		"-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", childPane, "-T", "worker")
	ctx := context.Background()
	adapter := f.adapter()
	parent, err := adapter.NamedCaller(ctx)
	if err != nil {
		t.Fatal(err)
	}
	child, err := adapter.FindNamedPeer(ctx, "child", "worker")
	if err != nil {
		t.Fatal(err)
	}
	m := Mail{Store: Store{StateRoot: filepath.Join(f.home, "state")}}
	interrupted := m
	interrupted.afterStep = func(step string) error {
		if step == "cross-inbox" {
			return errors.New("injected interruption after recipient publication")
		}
		return nil
	}
	first, err := interrupted.SendCrossWithReply(ctx, parent, child, "first", "", "", false)
	if err == nil || first.ID == "" {
		t.Fatalf("expected interrupted first publication with candidate ID: %+v %v", first, err)
	}
	claimed, err := m.Claim(ctx, child, first.ID)
	if err != nil || claimed == nil || !sameMessage(claimed.Message, first) {
		t.Fatalf("recipient could not claim interrupted publication: %+v %v", claimed, err)
	}
	if _, _, state := m.Summary(ctx, parent, "worker"); state.DraftCount == nil || *state.DraftCount != 1 {
		t.Fatalf("pending sender draft missing: %+v", state)
	}
	second, err := m.SendCrossWithReply(ctx, parent, child, "second", "", "", false)
	if err != nil || second.ID == first.ID {
		t.Fatalf("recovery and next publication: %+v %v", second, err)
	}
	if state := stateForTest(ctx, m, parent); !state.Known {
		t.Fatalf("source state did not recover: %+v", state)
	}
	parentSnapshot, err := parent.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	parentName, err := Name(parentSnapshot.Root)
	if err != nil {
		t.Fatal(err)
	}
	firstSent := filepath.Join(m.Store.StateRoot, parentName, "agents", "worker", "sent", first.ID+".md")
	if _, err := os.Stat(firstSent); err != nil {
		t.Fatalf("recovered sender copy absent: %v", err)
	}
	childSnapshot, err := child.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	childName, err := Name(childSnapshot.Root)
	if err != nil {
		t.Fatal(err)
	}
	firstInbox := filepath.Join(m.Store.StateRoot, childName, "agents", "worker", "inbox", first.ID+".md")
	if _, err := os.Stat(firstInbox); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("recovered delivery recreated an already claimed inbox message: %v", err)
	}
}

func TestTmuxInterruptedCrossSendDoesNotBlockOtherRoutes(t *testing.T) {
	for _, step := range []string{"cross-intent", "cross-inbox"} {
		t.Run(step, func(t *testing.T) {
			f := newTmuxFixture(t)
			localPane := f.run(t, "new-window", "-d", "-t", "one", "-n", "local", "-c", f.repo,
				"-P", "-F", "#{pane_id}", "exec sleep 120")
			f.run(t, "select-pane", "-t", localPane, "-T", "approver")
			for _, name := range []string{"child", "sibling"} {
				root := filepath.Join(f.home, name)
				if err := os.Mkdir(root, 0o700); err != nil {
					t.Fatal(err)
				}
				pane := f.run(t, "new-session", "-d", "-s", name, "-c", root,
					"-P", "-F", "#{pane_id}", "exec sleep 120")
				f.run(t, "select-pane", "-t", pane, "-T", "worker")
			}
			ctx := context.Background()
			adapter := f.adapter()
			parent, err := adapter.NamedCaller(ctx)
			if err != nil {
				t.Fatal(err)
			}
			child, err := adapter.FindNamedPeer(ctx, "child", "worker")
			if err != nil {
				t.Fatal(err)
			}
			sibling, err := adapter.FindNamedPeer(ctx, "sibling", "worker")
			if err != nil {
				t.Fatal(err)
			}
			local := adapter
			local.Pane = localPane
			m := Mail{Store: Store{StateRoot: filepath.Join(f.home, "state")}}
			request, err := m.SendCrossWithReply(ctx, parent, child, "question", "", "", true)
			if err != nil {
				t.Fatal(err)
			}
			if claimed, err := m.Claim(ctx, child, request.ID); err != nil || claimed == nil {
				t.Fatalf("seed request POP: %+v %v", claimed, err)
			}

			interrupted := m
			interrupted.afterStep = func(current string) error {
				if current == step {
					return errors.New("injected cross-session interruption")
				}
				return nil
			}
			pending, err := interrupted.SendCrossWithReply(ctx, parent, child, "pending", "", "", false)
			if err == nil || pending.ID == "" {
				t.Fatalf("expected interrupted send: %+v %v", pending, err)
			}
			parentSnapshot, err := parent.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			parentName, err := Name(parentSnapshot.Root)
			if err != nil {
				t.Fatal(err)
			}
			intentPath := filepath.Join(m.Store.StateRoot, parentName, "transactions", "cross_send-"+pending.ID+".json")
			intentBefore, err := os.ReadFile(intentPath)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, state := m.Summary(ctx, parent, "worker"); state.DraftCount == nil || *state.DraftCount != 1 {
				t.Fatalf("pending source draft missing: %+v", state)
			}
			if step == "cross-inbox" {
				if claimed, err := m.Claim(ctx, child, pending.ID); err != nil || claimed == nil || !sameMessage(claimed.Message, pending) {
					t.Fatalf("child POP before source recovery: %+v %v", claimed, err)
				}
			}

			other, err := m.SendCrossWithReply(ctx, parent, sibling, "other peer", "", "", false)
			if err != nil {
				t.Fatalf("A to C blocked by B intent: %v", err)
			}
			if claimed, err := m.Claim(ctx, sibling, other.ID); err != nil || claimed == nil || !sameMessage(claimed.Message, other) {
				t.Fatalf("C POP: %+v %v", claimed, err)
			}
			reply, err := m.SendCrossWithReply(ctx, child, parent, "answer", request.ID, request.InputRequestID, false)
			if err != nil || !exactAnswer(request, reply) {
				t.Fatalf("B to A exact reply blocked: %+v %v", reply, err)
			}
			if claimed, err := m.Claim(ctx, parent, reply.ID); err != nil || claimed == nil || !sameMessage(claimed.Message, reply) {
				t.Fatalf("A reply POP: %+v %v", claimed, err)
			}
			outgoing, err := m.Send(ctx, parent, "approver", "local outgoing", "", false)
			if err != nil {
				t.Fatalf("local A send blocked: %v", err)
			}
			if claimed, err := m.Claim(ctx, local, outgoing.ID); err != nil || claimed == nil || !sameMessage(claimed.Message, outgoing) {
				t.Fatalf("local recipient POP: %+v %v", claimed, err)
			}
			incoming, err := m.Send(ctx, local, "worker", "local incoming", "", false)
			if err != nil {
				t.Fatalf("local A inbound send blocked: %v", err)
			}
			if claimed, err := m.Claim(ctx, parent, incoming.ID); err != nil || claimed == nil || !sameMessage(claimed.Message, incoming) {
				t.Fatalf("local A POP: %+v %v", claimed, err)
			}
			intentAfter, err := os.ReadFile(intentPath)
			if err != nil || string(intentAfter) != string(intentBefore) {
				t.Fatalf("unrelated traffic altered B intent: %v", err)
			}
			if _, _, state := m.Summary(ctx, parent, "worker"); state.DraftCount == nil || *state.DraftCount != 1 {
				t.Fatalf("unrecovered B draft missing: %+v", state)
			}

			if _, err := m.SendCrossWithReply(ctx, parent, child, "resume exact peer", "", "", false); err != nil {
				t.Fatalf("exact B recovery: %v", err)
			}
			if step == "cross-intent" {
				if claimed, err := m.Claim(ctx, child, pending.ID); err != nil || claimed == nil || !sameMessage(claimed.Message, pending) {
					t.Fatalf("B delivery after recovery: %+v %v", claimed, err)
				}
			}
			if _, err := os.Stat(intentPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("recovered intent still present: %v", err)
			}
			childSnapshot, err := child.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			childName, err := Name(childSnapshot.Root)
			if err != nil {
				t.Fatal(err)
			}
			childBox := filepath.Join(m.Store.StateRoot, childName, "agents", "worker")
			if _, err := os.Stat(filepath.Join(childBox, "inbox", pending.ID+".md")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("recovery duplicated B inbox delivery: %v", err)
			}
			if _, err := os.Stat(filepath.Join(childBox, "read", pending.ID+".md")); err != nil {
				t.Fatalf("B read archive absent: %v", err)
			}
			if _, err := os.Stat(filepath.Join(m.Store.StateRoot, parentName, "agents", "worker", "sent", pending.ID+".md")); err != nil {
				t.Fatalf("one sender copy absent: %v", err)
			}
			if state := stateForTest(ctx, m, parent); !state.Known {
				t.Fatalf("source state did not settle: %+v", state)
			}
		})
	}
}

func TestTmuxSnapshotRejectsAmbiguousAndUnboundPanes(t *testing.T) {
	f := newTmuxFixture(t)
	second := f.run(t, "split-window", "-d", "-t", f.pane, "-c", f.repo, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", second, "-T", "approver")
	adapter := f.adapter()
	snapshot, err := adapter.Snapshot(context.Background())
	if err != nil || len(snapshot.Bindings) != 2 {
		t.Fatalf("distinct native roles: %#v %v", snapshot, err)
	}
	f.run(t, "select-pane", "-t", second, "-T", "worker")
	if s, err := adapter.Snapshot(context.Background()); err != nil || len(s.Bindings) != 1 || s.Caller.Owner.Pane != f.pane {
		t.Fatal("oldest pane did not win", s, err)
	}
	adapter.Pane = second
	if _, err := adapter.Snapshot(context.Background()); err == nil {
		t.Fatal("duplicate inherited the first pane's identity")
	}
	f.run(t, "select-pane", "-t", second, "-T", "unconfigured")
	adapter.Pane = second
	if _, err := adapter.Snapshot(context.Background()); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unbound caller accepted: %v", err)
	}
	adapter = f.adapter()
	adapter.Roles = []string{"worker", "worker"}
	if _, err := adapter.Snapshot(context.Background()); !errors.Is(err, ErrUnknown) {
		t.Fatalf("ambiguous configuration accepted: %v", err)
	}
	adapter = f.adapter()
	adapter.Pane = "one"
	if _, err := adapter.Snapshot(context.Background()); !errors.Is(err, ErrUnknown) {
		t.Fatalf("session name used as pane identity: %v", err)
	}
}

func TestTmuxOwnershipVerifiesLiveAndRemovedSessions(t *testing.T) {
	f := newTmuxFixture(t)
	adapter := f.adapter()
	old, err := adapter.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second := f.run(t, "new-session", "-d", "-s", "two", "-c", f.repo, "-P", "-F", "#{pane_id}", "exec sleep 120")
	f.run(t, "select-pane", "-t", second, "-T", "worker")
	adapter.Pane = second
	next, err := adapter.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if next.Root != old.Root || sameRuntime(next.Caller.Owner, old.Caller.Owner) {
		t.Fatal("independent sessions aliased")
	}
	probe := func(owner Owner) (Liveness, error) { return adapter.Probe(context.Background(), owner) }
	if state, err := probe(old.Caller.Owner); err != nil || state != Alive {
		t.Fatalf("live session: %v %v", state, err)
	}
	if _, _, err := ResolveOwner(&old.Caller.Owner, next.Caller.Owner, probe); !errors.Is(err, ErrOwned) {
		t.Fatalf("live independent session accepted: %v", err)
	}
	f.run(t, "kill-session", "-t", old.Caller.Owner.Session)
	if state, err := probe(old.Caller.Owner); err != nil || state != Dead {
		t.Fatalf("verified removed session: %v %v", state, err)
	}
	if got, changed, err := ResolveOwner(&old.Caller.Owner, next.Caller.Owner, probe); err != nil || !changed || got != next.Caller.Owner {
		t.Fatalf("verified takeover: %#v %v %v", got, changed, err)
	}
	other := newTmuxFixture(t)
	otherSnapshot, err := other.adapter().Snapshot(context.Background())
	if err != nil || otherSnapshot.Caller.Owner.Incarnation == next.Caller.Owner.Incarnation ||
		otherSnapshot.Caller.Owner.Server == next.Caller.Owner.Server {
		t.Fatalf("independent servers aliased: %#v %v", otherSnapshot, err)
	}
}

func TestLaunchProcessLiveness(t *testing.T) {
	if processLiveness(os.Getpid()) != Alive || processLiveness(0) != Unknown {
		t.Fatal("portable process probe returned an unsupported state")
	}
}

func TestTmuxUnknownServerCannotAuthorizeTakeover(t *testing.T) {
	owner := Owner{
		Server: filepath.Join(t.TempDir(), "missing"), Session: "$1", Pane: "%1",
		Incarnation: fmt.Sprintf("%d:1:1:1:1", os.Getpid()),
	}
	state, err := (Tmux{Socket: owner.Server}).Probe(context.Background(), owner)
	if state != Unknown || !errors.Is(err, ErrUnknown) {
		t.Fatalf("failed lookup mistaken for death: %v %v", state, err)
	}
	var output tmuxBuffer
	if _, err := output.Write(make([]byte, 64*1024+1)); err == nil {
		t.Fatal("oversized identity silently truncated")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := tmuxOutput(ctx, filepath.Join(t.TempDir(), strconv.Itoa(os.Getpid())), "list-sessions"); err == nil {
		t.Fatal("cancelled lookup succeeded")
	}
}

func TestTmuxCLocaleWithoutParentPreservesIdentity(t *testing.T) {
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		t.Setenv(key, "C")
	}
	// A parent tmux otherwise implicitly enables UTF-8 client output.
	t.Setenv("TMUX", "")
	if err := os.Unsetenv("TMUX"); err != nil {
		t.Fatal(err)
	}
	f := newTmuxFixture(t)
	snapshot, err := f.adapter().Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Root != "~/repo" || snapshot.Caller.Owner.Pane != f.pane ||
		snapshot.Caller.Role != "worker" || len(snapshot.Bindings) != 1 {
		t.Fatalf("C locale corrupted native identity: %#v", snapshot)
	}
}

func TestPaneOptionAndNumericRoleSelection(t *testing.T) {
	f := newTmuxFixture(t)
	rt := f.adapter()
	ctx := context.Background()
	// Build a second window with the same role. Changing either title must not
	// change who owns the role, even when tmux lists the higher ID first.
	second := f.run(t, "new-window", "-d", "-t", "one", "-c", f.repo, "-P", "-F", "#{pane_id}", "exec sleep 120")
	for _, id := range []string{f.pane, second} {
		f.run(t, "set-option", "-p", "-t", id, "@panepals_role", "worker")
		f.run(t, "select-pane", "-t", id, "-T", "approver")
	}
	f.run(t, "swap-pane", "-d", "-s", second, "-t", f.pane)
	got, err := rt.Snapshot(ctx)
	if err != nil || got.Caller.Role != "worker" || len(got.Bindings) != 1 || got.Bindings[0].Owner.Pane != f.pane {
		t.Fatal(got, err)
	}
	rt.Pane = second
	if _, err := rt.Snapshot(ctx); err == nil {
		t.Fatal("nonselected caller acquired the role")
	}
	f.run(t, "kill-pane", "-t", f.pane)
	if s, err := rt.Snapshot(ctx); err != nil || s.Caller.Role != "worker" {
		t.Fatal(s, err)
	}
	f.run(t, "set-option", "-p", "-u", "-t", second, "@panepals_role")
	if s, err := rt.Snapshot(ctx); err != nil || s.Caller.Role != "approver" {
		t.Fatal(s, err)
	}
}

func TestFirstRoleBindingsComparesDecimalIDs(t *testing.T) {
	got := firstRoleBindings([]Binding{
		{Role: "worker", Owner: Owner{Pane: "%10"}},
		{Role: "worker", Owner: Owner{Pane: "%2"}},
		{Role: "approver", Owner: Owner{Pane: "%11"}},
	})
	if len(got) != 2 || got[0].Owner.Pane != "%2" || got[1].Owner.Pane != "%11" {
		t.Fatal(got)
	}
}
