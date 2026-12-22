package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/githubsync"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestRetryWorkspaceAdmissionRealFlockReleaseAndDeadline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.lock")
	holder, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	lock := func() {
		t.Helper()
		if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
	}
	unlock := func() { _ = syscall.Flock(int(holder.Fd()), syscall.LOCK_UN) }
	attempts, committed := 0, 0
	attempt := func() (bool, error) {
		attempts++
		file, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return true, err
		}
		defer func() { _ = file.Close() }()
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return true, workspace.ErrBusy
			}
			return true, err
		}
		defer func() { _ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN) }()
		committed++
		return false, nil
	}
	lock()
	go func() {
		time.Sleep(75 * time.Millisecond)
		unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := retryWorkspaceAdmission(ctx, attempt); err != nil || attempts < 2 || committed != 1 {
		t.Fatalf("released lock: attempts=%d committed=%d error=%v", attempts, committed, err)
	}
	lock()
	defer unlock()
	ctx, cancel = context.WithTimeout(context.Background(), 65*time.Millisecond)
	defer cancel()
	if err := retryWorkspaceAdmission(ctx, attempt); !errors.Is(err, context.DeadlineExceeded) || !githubLockContention(err) || committed != 1 {
		t.Fatalf("sustained lock: committed=%d error=%v", committed, err)
	}
	hard := errors.New("hard error")
	called := 0
	if err := retryWorkspaceAdmission(context.Background(), func() (bool, error) {
		called++
		return true, hard
	}); !errors.Is(err, hard) || called != 1 {
		t.Fatalf("hard error retried: calls=%d error=%v", called, err)
	}
}

func TestGithubSyncStatePathIsPerIssueUnderTheStateHome(t *testing.T) {
	issue, err := githubsync.ParseIssueURL("https://github.com/o/r/issues/12")
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	got, err := githubSyncState(issue)
	if want := filepath.Join(state, "panepals", "github-sync", "o", "r", "12.json"); err != nil || got != want {
		t.Fatalf("got %q want %q (%v)", got, want, err)
	}
	t.Setenv("XDG_STATE_HOME", "relative/state")
	t.Setenv("HOME", state)
	got, err = githubSyncState(issue)
	if want := filepath.Join(state, ".local", "state", "panepals", "github-sync", "o", "r", "12.json"); err != nil || got != want {
		t.Fatalf("fallback got %q want %q (%v)", got, want, err)
	}
}

func TestGithubSyncRejectsBadArgumentsBeforeTouchingAnything(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"https://github.com/o/r/issues/1", "extra"},
		{"https://github.com/o/r/pull/1"},
		{"http://github.com/o/r/issues/1"},
		{"https://github.com/o/r/issues/1#issuecomment-2"},
		{"--unknown", "https://github.com/o/r/issues/1"},
	} {
		if err := RunWorkspaceGithubSync(args); err == nil {
			t.Errorf("args %q accepted", args)
		}
	}
	if err := RunWorkspaceGithubSync([]string{"https://github.com/o/r/pull/1"}); err == nil || !strings.Contains(err.Error(), "ISSUE_URL") {
		t.Errorf("unhelpful error: %v", err)
	}
	if err := RunWorkspaceGithubSync([]string{"--to", "coordinator", "https://github.com/o/r/issues/1"}); err == nil || !strings.Contains(err.Error(), "sync-gh-issue") {
		t.Errorf("missing launch guidance: %v", err)
	}
}

func TestGithubSyncBindingClaimPathIsNamedByTheBindingKey(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	b := workspace.ExternalBinding{Root: "/srv/channel", Workspace: "~/repo", Session: "team", Node: "worker"}
	got, err := githubSyncBinding(b)
	if want := filepath.Join(state, "panepals", "github-sync", "bindings", b.Key()+".json"); err != nil || got != want {
		t.Fatalf("got %q want %q (%v)", got, want, err)
	}
	other := b
	other.Session = "other"
	if again, _ := githubSyncBinding(other); again == got {
		t.Fatal("different bindings share a claim file")
	}
}

func TestGithubSyncStateKeepsSingleMixedCaseLegacyFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", home)
	issue, err := githubsync.ParseIssueURL("https://github.com/Owner/Repo/issues/123")
	if err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(home, "panepals", "github-sync", "Owner", "Repo", "123.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := githubSyncState(issue)
	if err != nil || got != legacy {
		t.Fatalf("legacy state path: %q %v", got, err)
	}
	canonical := filepath.Join(home, "panepals", "github-sync", "owner", "repo", "123.json")
	if err := os.MkdirAll(filepath.Dir(canonical), 0o700); err != nil {
		t.Fatal(err)
	}
	legacyInfo, err := os.Stat(filepath.Dir(legacy))
	if err != nil {
		t.Fatal(err)
	}
	canonicalInfo, err := os.Stat(filepath.Dir(canonical))
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(legacyInfo, canonicalInfo) {
		return // Case-insensitive filesystem cannot hold both variants.
	}
	if err := os.WriteFile(canonical, []byte(`{"version":1,"initialized":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := githubSyncState(issue); err == nil || !strings.Contains(err.Error(), "conflicting mixed-case") {
		t.Fatalf("conflicting legacy states accepted: %v", err)
	}
}

func TestGithubDaemonRetriesOnlyContention(t *testing.T) {
	for _, err := range []error{githubsync.ErrStateBusy, workspace.ErrBusy, errors.Join(errAdmissionTimeout, nil)} {
		if !githubLockContention(err) {
			t.Fatalf("did not recognize %v", err)
		}
	}
	for _, err := range []error{nil, context.Canceled, context.DeadlineExceeded, errors.New(githubsync.ErrStateBusy.Error()), errors.Join(workspace.ErrBusy, errors.New("renewal failed"))} {
		if githubLockContention(err) {
			t.Fatalf("masked %v", err)
		}
	}
}

func TestGithubDaemonDefersBusyPassButStopsOnHardFailure(t *testing.T) {
	t.Setenv(githubDaemonEnv, "")
	if err := githubPassResult(githubsync.ErrStateBusy); err != githubsync.ErrStateBusy {
		t.Fatalf("one-shot: %v", err)
	}
	t.Setenv(githubDaemonEnv, "1")
	hard := errors.New("repository visibility changed")
	attempts := 0
	err := daemonLoop(t.Context(), func(context.Context) (time.Time, error) { return time.Now(), nil }, func(context.Context) error {
		attempts++
		switch attempts {
		case 1:
			return githubPassResult(githubsync.ErrStateBusy)
		case 2:
			return githubPassResult(errAdmissionTimeout)
		case 3:
			return githubPassResult(nil)
		case 4:
			return githubPassResult(hard)
		default:
			t.Fatal("continued after hard failure")
			return hard
		}
	})
	if err != hard || attempts != 4 {
		t.Fatalf("attempts=%d err=%v", attempts, err)
	}
}
