package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseDaemonArgsAllowlist(t *testing.T) {
	for _, tc := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"--", "heartbeat"}, false},
		{[]string{"--", "heartbeat", "--from", "owner", "--to", "coordinator"}, true},
		{[]string{"--", "heartbeat", "--to", "coordinator", "--from", "owner"}, true},
		{[]string{"--", "heartbeat", "--from=owner", "--to=coordinator"}, true},
		{[]string{"--", "heartbeat", "--from", "owner", "--to", "coordinator", "--to", "other"}, false},
		{[]string{"--", "heartbeat", "--from", "owner", "--to", "coordinator", "--unknown"}, false},
		{[]string{"--", "heartbeat", "--from", "owner", "--to"}, false},
		{[]string{"--", "heartbeat", "--from", "owner", "--to", ""}, false},
		{[]string{"--every", "10s", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, true},
		{[]string{"--every", "1s", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, true},
		{[]string{"--every", "0s", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, false},
		{[]string{"--every", "1us", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, false},
		{[]string{"--config", "/tmp/panepals.md", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, true},
		{[]string{"--config", "", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, false},
		{[]string{"heartbeat"}, false},
		{[]string{"--", "sync-gh-issue"}, false},
		{[]string{"--", "sync-gh-issue", ""}, false},
		{[]string{"--", "sync-gh-issue", "--help"}, false},
		{[]string{"--", "sync-gh-issue", "https://github.com/o/r/issues/1", "extra"}, false},
		{[]string{"--", "heartbeat", "extra"}, false},
		{[]string{"--", "GitHub-Sync", "https://github.com/o/r/issues/1"}, false},
		{[]string{"--", "sh", "-c", "true"}, false},
		{[]string{"--every", "-1s", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, false},
		{[]string{"--config", "relative.md", "--", "heartbeat", "--from", "owner", "--to", "coordinator"}, false},
	} {
		_, err := parseDaemonArgs(tc.args)
		if (err == nil) != tc.ok {
			t.Errorf("args %q: error %v, want success %t", tc.args, err, tc.ok)
		}
	}
}

func TestHeartbeatRouteArgsSharedForms(t *testing.T) {
	for _, args := range [][]string{
		{"--from", "owner", "--to", "coordinator"},
		{"--to", "coordinator", "--from", "owner"},
		{"--from=owner", "--to=coordinator"},
		{"--from", "other", "--to", "coordinator"},
	} {
		for _, allowConfig := range []bool{false, true} {
			got, err := parseHeartbeatRouteArgs(args, allowConfig)
			if err != nil || got.to != "coordinator" {
				t.Fatalf("args=%q allowConfig=%t: to=%q err=%v", args, allowConfig, got, err)
			}
		}
	}
	for _, args := range [][]string{
		{"--to", "coordinator"},
		{"--from", "heartbeat", "--to", "coordinator"},
		{"--from", "owner", "--to", ""},
		{"--from", "owner", "--to", "coordinator", "--to", "other"},
		{"--from", "owner", "--to", "coordinator", "--unknown"},
		{"--from", "owner", "--to", "coordinator", "extra"},
	} {
		for _, allowConfig := range []bool{false, true} {
			if _, err := parseHeartbeatRouteArgs(args, allowConfig); err == nil {
				t.Fatalf("args=%q allowConfig=%t accepted", args, allowConfig)
			}
		}
	}
}

func TestDaemonChildPreservesExitAndStreams(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "panepals")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'out\\n'\nprintf 'err\\n' >&2\nexit 7\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutWriter, stderrWriter
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
	err = daemonRunChild(context.Background(), daemonOptions{Task: "heartbeat"})
	_ = stdoutWriter.Close()
	_ = stderrWriter.Close()
	stdout, outErr := io.ReadAll(stdoutReader)
	if outErr != nil {
		t.Fatal(outErr)
	}
	stderr, readErr := io.ReadAll(stderrReader)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var exit interface{ ExitCode() int }
	if !errors.As(err, &exit) || exit.ExitCode() != 7 || string(stdout) != "out\n" || string(stderr) != "err\n" {
		t.Fatalf("exit=%v stdout=%q stderr=%q", err, stdout, stderr)
	}
}

func TestDaemonLoopWaitsForChildAndStopsOnFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runs, active := 0, false
	err := daemonLoop(ctx, func(context.Context) (time.Time, error) {
		if active {
			t.Fatal("scheduled while child active")
		}
		return time.Now().Add(-time.Second), nil
	}, func(context.Context) error {
		if active {
			t.Fatal("overlapping child")
		}
		active = true
		defer func() { active = false }()
		runs++
		if runs == 2 {
			return errors.New("child failed")
		}
		return nil
	})
	if runs != 2 || err == nil || !strings.Contains(err.Error(), "child failed") {
		t.Fatalf("runs=%d err=%v", runs, err)
	}
}

func TestDaemonLoopCancellationBeforeDue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	called := false
	cancel()
	err := daemonLoop(ctx, func(context.Context) (time.Time, error) {
		return time.Now().Add(time.Hour), nil
	}, func(context.Context) error { called = true; return nil })
	if err != nil || called {
		t.Fatalf("err=%v called=%t", err, called)
	}
}

func TestDaemonRunChildResolvesFreshExecutable(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	result := filepath.Join(t.TempDir(), "runs")
	for dir, label := range map[string]string{first: "old", second: "new"} {
		path := filepath.Join(dir, "panepals")
		script := "#!/bin/sh\nprintf '%s:%s\\n' '" + label + "' \"$*\" >> \"$POSTMAN_TEST_RUNS\"\n"
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("POSTMAN_TEST_RUNS", result)
	t.Setenv("PATH", first)
	if err := daemonRunChild(context.Background(), daemonOptions{Task: "heartbeat"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", second)
	if err := daemonRunChild(context.Background(), daemonOptions{Task: "heartbeat"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old:heartbeat\nnew:heartbeat\n" {
		t.Fatalf("runs: %q", got)
	}
}

func TestDaemonChildUsesStartupPane(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "panepals")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\n' \"$TMUX_PANE\" > \"$POSTMAN_TEST_PANE\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "pane")
	t.Setenv("PATH", dir)
	t.Setenv("POSTMAN_TEST_PANE", out)
	t.Setenv("TMUX_PANE", "%plain")
	if err := daemonRunChild(context.Background(), daemonOptions{Task: "heartbeat", Pane: "%sender"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != "%sender\n" {
		t.Fatalf("child pane: %q %v", got, err)
	}
}

func TestDaemonStartupFindsUniqueTaskCallerBeforeScheduling(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	base, err := os.MkdirTemp("/tmp", "pm-daemon-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	home := filepath.Join(base, "home")
	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".zshenv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	socket := filepath.Join(base, "s")
	run := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "tmux", append([]string{"-S", socket}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("owned tmux %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	plain := run("-f", "/dev/null", "new-session", "-d", "-s", "work", "-c", repo, "-P", "-F", "#{pane_id}", "exec sleep 120")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "tmux", "-S", socket, "kill-server").Run()
	})
	run("select-pane", "-t", plain, "-T", "worker")
	t.Setenv("TMUX", socket+",0,0")
	t.Setenv("TMUX_PANE", plain)
	config := filepath.Join(base, "panepals.md")
	content := "---\ninterface_node: coordinator\ndaemon:\n  defaults:\n    heartbeat:\n      every: 30m\n      body: check\n---\n## `edges`\n```mermaid\ngraph LR\ncoordinator --- worker\ncoordinator --- helper\n```\n## `coordinator`\nCoordinator\n## `worker`\nWorker\n## `helper`\nHelper\n"
	if err := os.WriteFile(config, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	selectPane := func(task string) (string, string, error) {
		options := daemonOptions{Config: config, Task: task}
		if task == "heartbeat" {
			options.Args = []string{"--from", "worker", "--to", "coordinator"}
		}
		return daemonStartupPane(context.Background(), &options)
	}
	if pane, role, err := selectPane("heartbeat"); err == nil || pane != "" || role != "" || !strings.Contains(err.Error(), "heartbeat recipient has no matching verified local binding") {
		t.Fatalf("heartbeat startup without a recipient: %s %s %v", pane, role, err)
	}
	add := func(role string) string {
		pane := run("new-window", "-d", "-t", "work", "-c", repo, "-P", "-F", "#{pane_id}", "exec sleep 120")
		run("select-pane", "-t", pane, "-T", role)
		return pane
	}
	interfacePane := add("coordinator")
	if pane, role, err := selectPane("heartbeat"); err != nil || pane != plain || role != "" {
		t.Fatalf("zero titled heartbeat panes: %s %s %v", pane, role, err)
	}
	t.Setenv("TMUX_PANE", interfacePane)
	if pane, role, err := selectPane("external"); err != nil || pane != interfacePane || role != "coordinator" {
		t.Fatalf("external caller: %s %s %v", pane, role, err)
	}
	t.Setenv("TMUX_PANE", plain)
	senderPane := add("heartbeat")
	if pane, role, err := selectPane("heartbeat"); err != nil || pane != plain || role != "" {
		t.Fatalf("one titled heartbeat pane: %s %s %v", pane, role, err)
	}
	bin := filepath.Join(base, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\nprintf '%s\\n' \"$TMUX_PANE\" > \"$POSTMAN_TEST_PANE\"\nexit 7\n"
	if err := os.WriteFile(filepath.Join(bin, "panepals"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(base, "child-pane")
	t.Setenv("POSTMAN_TEST_PANE", out)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tc := range []struct{ task, pane, role string }{
		{"heartbeat", plain, ""},
	} {
		t.Setenv("TMUX_PANE", tc.pane)
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		oldStderr := os.Stderr
		os.Stderr = writer
		args := []string{"--config", config, "--every", "1s", "--", tc.task}
		startupLine := "startup caller pane " + tc.pane
		args = append(args, "--from", "worker", "--to", "coordinator")
		runErr := RunDaemon(args)
		os.Stderr = oldStderr
		_ = writer.Close()
		warning, _ := io.ReadAll(reader)
		_ = reader.Close()
		var exit interface{ ExitCode() int }
		if !errors.As(runErr, &exit) || exit.ExitCode() != 7 || !strings.Contains(string(warning), startupLine) {
			t.Fatalf("%s startup err=%v stderr=%q", tc.task, runErr, warning)
		}
		childPane, err := os.ReadFile(out)
		if err != nil || string(childPane) != tc.pane+"\n" {
			t.Fatalf("%s child pane=%q err=%v", tc.task, childPane, err)
		}
	}
	t.Setenv("TMUX_PANE", senderPane)
	if pane, role, err := selectPane("heartbeat"); err != nil || pane != senderPane || role != "" {
		t.Fatalf("heartbeat-titled physical caller: %s %s %v", pane, role, err)
	}
	t.Setenv("TMUX_PANE", plain)
	add("heartbeat")
	if pane, role, err := selectPane("heartbeat"); err != nil || pane != plain || role != "" {
		t.Fatalf("multiple titled heartbeat panes: %s %s %v", pane, role, err)
	}
	add("coordinator")
	t.Setenv("TMUX_PANE", interfacePane)
	if pane, role, err := selectPane("external"); err == nil || pane != "" || role != "" {
		t.Fatalf("duplicate interface panes bypassed verification: %s %s %v", pane, role, err)
	}
}
