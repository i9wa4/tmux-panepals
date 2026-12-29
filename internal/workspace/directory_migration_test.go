package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhysicalAdmissionSelectsOneHomePrefixedDirectory(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	home := filepath.Join(parent, "HOME")
	work := filepath.Join(home, "work")
	outside := filepath.Join(parent, "outside")
	for _, dir := range []string{work, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(home, "alias")
	escape := filepath.Join(home, "escape")
	for link, target := range map[string]string{alias: work, escape: outside} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	store := Store{Home: home, StateRoot: filepath.Join(parent, "state")}
	for _, input := range []string{alias, work} {
		store.VisiblePath = input
		store.VisibleRoot = "~/work"
		root, err := CanonicalRoot(input, home)
		if err != nil || root != "~/work" {
			t.Fatalf("admission %q yielded %q: %v", input, root, err)
		}
		rt := storageRuntime()
		rt.snapshot.Root = root
		if err := store.WithVerified(ctx, rt, func(ws *os.Root, _ Snapshot) error {
			if !strings.HasSuffix(filepath.Base(ws.Name()), "--H--alias") {
				t.Fatalf("wrong directory for %q: %s", input, ws.Name())
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, input := range []string{escape, outside} {
		if root, err := CanonicalRoot(input, home); root != "" || err == nil {
			t.Fatalf("outside input %q admitted as %q: %v", input, root, err)
		}
	}
	entries, err := os.ReadDir(store.StateRoot)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected one workspace and locks, got %v: %v", entries, err)
	}
}

func TestOfflineDirectoryMigrationPreservesClaims(t *testing.T) {
	for _, layout := range []string{"old-readable", "old-linked"} {
		t.Run(layout, func(t *testing.T) {
			ctx := context.Background()
			m := mailFixture(t)
			worker, peer := mailRuntime("worker"), mailRuntime("peer")
			const root = "~/work/team-a"
			worker.snapshot.Root, peer.snapshot.Root = root, root
			previous, _ := Name(root)
			legacy, _ := legacyName(root)
			first, err := m.Send(ctx, worker, "peer", "already claimed", "", true)
			if err != nil {
				t.Fatal(err)
			}
			claimed, err := m.Claim(ctx, peer, "")
			if err != nil || claimed == nil || claimed.Message.ID != first.ID {
				t.Fatalf("old claim: %+v, %v", claimed, err)
			}
			var approval Message
			if err := m.Store.WithVerified(ctx, worker, func(ws *os.Root, _ Snapshot) error {
				op, err := newAvailableMailIdentity(ws)
				if err != nil {
					return err
				}
				id, err := newAvailableMailIdentity(ws)
				if err != nil {
					return err
				}
				body, err := json.Marshal(ApprovalRequest{
					Version: 2, Command: "fixture only", OperationID: op.ID,
					Reason: "verify migration", CWD: m.Store.StateRoot, Shell: "/bin/sh",
				})
				if err != nil {
					return err
				}
				approval = Message{
					Kind: "execution-request", ID: id.ID, CreatedAt: id.CreatedAt,
					From: "worker", To: "peer", NeedsReply: true,
					InputRequestID: "ireq_0123456789abcdef0123456789abcdef",
					Body:           string(body), GuidanceVersion: 4,
				}
				if err := validateMessage(approval); err != nil {
					return err
				}
				return m.begin(ws, mailTransaction{Version: 1, Kind: "send", Message: approval, Body: approval.Body})
			}); err != nil {
				t.Fatal(err)
			}
			waiter, err := m.executionWaiter(ctx, worker, approval)
			if err != nil {
				t.Fatal(err)
			}
			approvalClaim, err := m.Claim(ctx, peer, "")
			if err != nil || approvalClaim == nil || approvalClaim.Message.ID != approval.ID {
				_ = waiter.Close()
				t.Fatalf("approval claim: %+v, %v", approvalClaim, err)
			}
			decision, err := m.DecideExecution(ctx, peer, approval.ID, "fixture decision", false)
			if err != nil || !exactAnswer(approval, decision) || !m.WaitingExecutionReply(ctx, worker, decision) {
				_ = waiter.Close()
				t.Fatalf("exact waiting approval decision: %+v, %v", decision, err)
			}
			if err := waiter.Close(); err != nil {
				t.Fatal(err)
			}
			pending, err := m.Send(ctx, worker, "peer", "still pending", "", true)
			if err != nil {
				t.Fatal(err)
			}
			oldPath := filepath.Join(m.Store.StateRoot, previous)
			base, err := os.OpenRoot(m.Store.StateRoot)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = base.Close() }()
			oldName := previous
			if layout == "old-linked" {
				if err := base.Rename(previous, legacy); err != nil {
					t.Fatal(err)
				}
				if err := base.Symlink(legacy, previous); err != nil {
					t.Fatal(err)
				}
				oldName = legacy
				oldPath = filepath.Join(m.Store.StateRoot, legacy)
			}
			if err := replaceJSON(base, filepath.Join(oldName, "workspace.json"), workspaceRecord{1, root, oldName}); err != nil {
				t.Fatal(err)
			}
			preserved := []string{
				"runtime/binding.json",
				filepath.Join("agents", "peer", "executions", "decisions", approval.ID+".json"),
				filepath.Join("agents", "peer", "executions", "decisions", "by-message", decision.ID+".json"),
				filepath.Join("agents", "peer", "read", approval.ID+".pop.json"),
				filepath.Join("agents", "worker", "executions", "waiters", approval.ID+".json"),
				filepath.Join("agents", "peer", "inbox", pending.ID+".md"),
				filepath.Join("agents", "peer", "read", first.ID+".md"),
				filepath.Join("agents", "peer", "read", first.ID+".pop.json"),
				filepath.Join("agents", "worker", "sent", first.ID+".md"),
			}
			before := make(map[string][]byte)
			for _, entry := range preserved {
				raw, err := os.ReadFile(filepath.Join(oldPath, entry))
				if err != nil {
					t.Fatal(err)
				}
				before[entry] = raw
			}
			m.Store.Home = t.TempDir()
			name, err := m.Store.directoryName(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := m.Store.WithVerified(ctx, worker, noMutation); err == nil || !strings.Contains(err.Error(), "requires offline directory migration") {
				t.Fatalf("unmigrated directory: %v", err)
			}
			if _, err := base.Lstat(name); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("created replacement workspace: %v", err)
			}
			// This directory tree and offline transition belong only to this fixture.
			if layout == "old-linked" {
				if err := base.Remove(previous); err != nil {
					t.Fatal(err)
				}
			}
			if err := base.Rename(filepath.Base(oldPath), name); err != nil {
				t.Fatal(err)
			}
			if err := replaceJSON(base, filepath.Join(name, "workspace.json"), workspaceRecord{workspaceRecordVersion, root, name}); err != nil {
				t.Fatal(err)
			}
			for _, entry := range preserved {
				raw, err := base.ReadFile(filepath.Join(name, entry))
				if err != nil || !bytes.Equal(raw, before[entry]) {
					t.Fatalf("changed %s: %v", entry, err)
				}
			}
			if _, err := m.DecideExecution(ctx, peer, approval.ID, "attempt duplicate", true); err == nil {
				t.Fatal("migrated exact decision could be reserved again")
			}
			if m.WaitingExecutionReply(ctx, worker, decision) {
				t.Fatal("an old waiter record authorized a new foreground invocation")
			}
			routedRequest, routedReply := approval, decision
			routedRequest.FromSession, routedRequest.ToSession = "old-origin", "old-target"
			routedReply.FromSession, routedReply.ToSession = "old-target", "old-origin"
			if !exactAnswer(routedRequest, routedReply) {
				t.Fatal("original route lost exact correlation")
			}
			routedReply.ToSession = "new-origin"
			if exactAnswer(routedRequest, routedReply) {
				t.Fatal("new session label inherited old reply authority")
			}
			if err := m.WithSkillClaim(ctx, peer, first.ID, func(_ *os.Root, _ Binding, got Claimed) error {
				if got.Receipt != claimed.Receipt || got.Path != filepath.Join(m.Store.StateRoot, name, "agents", "peer", "read", first.ID+".md") {
					t.Fatalf("existing claim changed: %+v", got)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := m.WithSkillClaim(ctx, worker, first.ID, func(*os.Root, Binding, Claimed) error {
				t.Fatal("wrong role obtained a claimed archive")
				return nil
			}); err == nil {
				t.Fatal("wrong role claim was accepted")
			}
			got, err := m.Claim(ctx, peer, "")
			if err != nil || got == nil || got.Message.ID != pending.ID || got.Message.InputRequestID != pending.InputRequestID {
				t.Fatalf("pending claim changed: %+v, %v", got, err)
			}
			if again, err := m.Claim(ctx, peer, ""); err != nil || again != nil {
				t.Fatalf("claim replay: %+v, %v", again, err)
			}
		})
	}
}

func TestWorkspaceSelectionRejectsUnresolvedRecordsEvenAtPreferredName(t *testing.T) {
	for _, kind := range []string{"duplicate", "unreadable", "historical-dangling"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			store := Store{Home: t.TempDir(), StateRoot: t.TempDir()}
			rt := storageRuntime()
			rt.snapshot.Root = "~/work/team-a"
			if err := store.WithVerified(ctx, rt, noMutation); err != nil {
				t.Fatal(err)
			}
			base, err := os.OpenRoot(store.StateRoot)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = base.Close() }()
			switch kind {
			case "duplicate":
				err = store.createWorkspace(base, "other-visible-spelling", rt.snapshot)
			case "unreadable":
				err = base.Mkdir("missing-workspace-record", 0o700)
			case "historical-dangling":
				legacy, nameErr := legacyName(rt.snapshot.Root)
				if nameErr != nil {
					t.Fatal(nameErr)
				}
				oldAlias := shortenedName(strings.ReplaceAll(legacy, "%2D", "-"), legacy)
				err = base.Symlink(legacy, oldAlias)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := store.WithVerified(ctx, rt, func(*os.Root, Snapshot) error {
				t.Fatal("ambiguous or unresolved history reached workspace mutation")
				return nil
			}); err == nil {
				t.Fatal("unresolved state opened a mailbox")
			}
		})
	}
}

func TestWorkspaceSelectionPreservesStoredCase(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "Alias")
	if err := os.Symlink(repo, alias); err != nil {
		t.Fatal(err)
	}
	otherCase := filepath.Join(home, "alias")
	if _, err := os.Stat(otherCase); errors.Is(err, os.ErrNotExist) {
		t.Skip("fixture volume distinguishes path case")
	} else if err != nil {
		t.Fatal(err)
	}
	store := Store{Home: home, VisiblePath: alias, VisibleRoot: "~/repo", StateRoot: t.TempDir()}
	rt := storageRuntime()
	var original string
	if err := store.WithVerified(ctx, rt, func(ws *os.Root, _ Snapshot) error {
		original = ws.Name()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store.VisiblePath = otherCase
	if err := store.WithVerified(ctx, rt, func(ws *os.Root, _ Snapshot) error {
		if ws.Name() != original || !strings.HasSuffix(original, "--Alias") {
			t.Fatalf("workspace spelling changed from %q to %q", original, ws.Name())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	base, err := os.OpenRoot(store.StateRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = base.Close() }()
	unrelated := storageRuntime()
	unrelated.snapshot.Root = "~/unrelated"
	if err := store.createWorkspace(base, "SHADOW", unrelated.snapshot); err != nil {
		t.Fatal(err)
	}
	target := storageRuntime()
	target.snapshot.Root = "~/shadow"
	if err := store.WithVerified(ctx, target, func(ws *os.Root, _ Snapshot) error {
		if !strings.HasSuffix(filepath.Base(ws.Name()), "--shadow") {
			t.Fatalf("unrelated historical spelling selected: %s", ws.Name())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	hidden := storageRuntime()
	hidden.snapshot.Root = "~/.new/cased"
	if err := store.createWorkspace(base, ".new-Cased", hidden.snapshot); err != nil {
		t.Fatal(err)
	}
	if err := replaceJSON(base, filepath.Join(".new-Cased", "workspace.json"), workspaceRecord{1, hidden.snapshot.Root, ".new-Cased"}); err != nil {
		t.Fatal(err)
	}
	if err := store.WithVerified(ctx, hidden, noMutation); err == nil || !strings.Contains(err.Error(), "requires offline directory migration") {
		t.Fatalf("case-folded hidden history admitted: %v", err)
	}
}

func TestDotLegacyWorkspaceStopsInitialization(t *testing.T) {
	for root, wantLegacy := range map[string]string{
		"~/.hidden/repo": ".hidden-repo",
		"~/.new/repo":    ".new-repo",
	} {
		t.Run(wantLegacy, func(t *testing.T) {
			store := Store{Home: t.TempDir(), StateRoot: t.TempDir()}
			rt := storageRuntime()
			rt.snapshot.Root = root
			legacy, err := legacyName(rt.snapshot.Root)
			if err != nil || legacy != wantLegacy {
				t.Fatalf("invalid dot legacy fixture %q: %v", legacy, err)
			}
			base, err := os.OpenRoot(store.StateRoot)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = base.Close() }()
			if err := store.createWorkspace(base, legacy, rt.snapshot); err != nil {
				t.Fatal(err)
			}
			if err := replaceJSON(base, filepath.Join(legacy, "workspace.json"), workspaceRecord{1, rt.snapshot.Root, legacy}); err != nil {
				t.Fatal(err)
			}
			err = store.WithVerified(context.Background(), rt, noMutation)
			if err == nil || !strings.Contains(err.Error(), "requires offline directory migration") {
				t.Fatalf("hidden legacy state did not stop initialization: %v", err)
			}
			name, err := store.directoryName(rt.snapshot.Root)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := base.Lstat(name); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("created replacement workspace: %v", err)
			}
		})
	}
}

func TestVisibleWorkspacePathCannotNameAnotherWorkspace(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	parent := filepath.Join(home, "parent")
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(parent, alias); err != nil {
		t.Fatal(err)
	}
	store := Store{Home: home, StateRoot: t.TempDir(), VisiblePath: alias, VisibleRoot: "~/parent"}
	rt := storageRuntime()
	rt.snapshot.Root = "~/parent"
	if err := store.WithVerified(ctx, rt, func(ws *os.Root, _ Snapshot) error {
		if !strings.HasSuffix(filepath.Base(ws.Name()), "--alias") {
			t.Fatalf("origin failed to select lexical alias: %s", ws.Name())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, alias); err != nil {
		t.Fatal(err)
	}
	rt.snapshot.Root = "~/parent/child"
	if err := store.WithVerified(ctx, rt, func(ws *os.Root, _ Snapshot) error {
		if !strings.HasSuffix(filepath.Base(ws.Name()), "--parent--child") {
			t.Fatalf("origin hint renamed another workspace: %s", ws.Name())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
