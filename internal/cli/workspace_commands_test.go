package cli

import (
	"path/filepath"
	"testing"
)

func TestWorkspaceDefaultTopologyPathIsStableAcrossCWD(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PANEPALS_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	want := filepath.Join(home, ".config", "panepals", "panepals.md")
	for _, command := range []string{"send-heredoc", "pop", "get-status", "execute-heredoc", "approve", "decline"} {
		first, err := newWorkspaceFlags(command).parse(nil)
		if err != nil || first != want {
			t.Fatalf("%s default path: %q %v", command, first, err)
		}
		t.Chdir(t.TempDir())
		second, err := newWorkspaceFlags(command).parse(nil)
		if err != nil || second != first {
			t.Fatalf("%s changed with cwd: %q %v", command, second, err)
		}
	}
}

func TestWorkspaceTopologyPathXDGRejectsOverrides(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("PANEPALS_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	want := filepath.Join(xdg, "panepals", "panepals.md")
	if got, err := newWorkspaceFlags("pop").parse(nil); err != nil || got != want {
		t.Fatalf("XDG default path: %q %v", got, err)
	}
	explicit := filepath.Join(t.TempDir(), "other.md")
	if _, err := newWorkspaceFlags("pop").parse([]string{"--config", explicit}); err == nil {
		t.Fatal("removed --config accepted")
	}
	if _, err := newWorkspaceFlags("pop").parse([]string{"--config", explicit, "--postman-md", explicit}); err == nil {
		t.Fatal("removed alias accepted")
	}
	if _, err := newWorkspaceFlags("pop").parse([]string{"--config", explicit, "--config", explicit}); err == nil {
		t.Fatal("duplicate config accepted")
	}
	if _, err := newWorkspaceFlags("pop").parse([]string{"--config", "relative.md"}); err == nil {
		t.Fatal("relative explicit path accepted")
	}
	t.Setenv("XDG_CONFIG_HOME", "relative-xdg")
	if _, err := newWorkspaceFlags("pop").parse(nil); err == nil {
		t.Fatal("relative XDG directory accepted")
	}
	if _, err := newWorkspaceFlags("pop").parse([]string{"--config", explicit}); err == nil {
		t.Fatal("removed --config accepted")
	}
}

func TestRemovedDaemonCommandsAreUnknown(t *testing.T) {
	for _, command := range []string{"execute-bash", "reply-approval", "daemon", "resources", "channel-sync", "channel-report-heredoc", "sync-gh-issue", "sync-slack", "schedule-next", "start", "stop", "send", "inspect-daemon-submit", "inspect-command-approvals", "capture-profile", "reconcile-command-approval-reply-slot", "backfill-verdict-events"} {
		got := Dispatch(command, nil, Handlers{})
		if got.Err == nil || !got.ShowUsage {
			t.Fatalf("retired command %s still dispatches: %+v", command, got)
		}
	}
}

func TestStatusOnelineDispatchUsesOwnHandler(t *testing.T) {
	var got []string
	result := Dispatch("get-status", []string{"--oneline"}, Handlers{
		GetStatusOneline: func(args []string) error { got = args; return nil },
	})
	if result.Err != nil || result.ShowUsage || len(got) != 0 {
		t.Fatal(result, got)
	}
}

func TestWorkspaceSourceFallbackAndExplicitErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("PANEPALS_CONFIG", "")
	implicit, err := newWorkspaceFlags("pop").source(nil)
	if err != nil || !implicit.Builtin {
		t.Fatal(implicit, err)
	}
	t.Chdir(t.TempDir())
	again, err := newWorkspaceFlags("pop").source(nil)
	if err != nil || again != implicit {
		t.Fatal("cwd changed selection", again, err)
	}
	for _, args := range [][]string{{"--config="}, {"--config", ""}} {
		if _, err := newWorkspaceFlags("pop").source(args); err == nil {
			t.Fatal("explicit empty accepted", args)
		}
	}
	t.Setenv("PANEPALS_CONFIG", "/ignored.md")
	if inherited, err := newWorkspaceFlags("pop").source(nil); err != nil || inherited != implicit {
		t.Fatal("environment changed shared config", inherited, err)
	}
}
