package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/githubsync"
)

func TestDaemonEveryDoesNotChangeBuiltinReservationLifetime(t *testing.T) {
	for _, every := range []time.Duration{time.Second, time.Hour} {
		options, err := parseDaemonArgs([]string{"--every", every.String(), "--", "sync-gh-issue", "https://github.com/o/r/issues/1"})
		if err != nil || options.Every != every {
			t.Fatalf("--every %v: %+v %v", every, options, err)
		}
		lifetime, err := githubsync.BuiltinReservationLifetime(context.Background())
		if err != nil || lifetime != 15*time.Second {
			t.Fatalf("--every %v changed built-in reservation lifetime: %v %v", every, lifetime, err)
		}
	}
}

func TestParseDaemonArgsAllowlist(t *testing.T) {
	for _, tc := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"--", "heartbeat"}, false},
		{[]string{"--", "heartbeat", "--from", "remote", "--to", "coordinator"}, true},
		{[]string{"--", "heartbeat", "--to", "coordinator", "--from", "remote"}, true},
		{[]string{"--", "heartbeat", "--from=remote", "--to=coordinator"}, true},
		{[]string{"--", "heartbeat", "--from", "remote", "--to", "coordinator", "--to", "other"}, false},
		{[]string{"--", "heartbeat", "--from", "remote", "--to", "coordinator", "--unknown"}, false},
		{[]string{"--", "heartbeat", "--from", "remote", "--to"}, false},
		{[]string{"--", "heartbeat", "--from", "remote", "--to", ""}, false},
		{[]string{"--every", "10s", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, true},
		{[]string{"--every", "1s", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, true},
		{[]string{"--every", "0s", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, false},
		{[]string{"--every", "1us", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, false},
		{[]string{"--config", "/tmp/panepals.md", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, true},
		{[]string{"--config", "", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, false},
		{[]string{"heartbeat"}, false},
		{[]string{"--", "sync-gh-issue", "https://github.com/o/r/issues/1"}, true},
		{[]string{"--every", "5s", "--", "sync-gh-issue", "https://github.com/o/r/issues/1"}, true},
		{[]string{"--config", "/tmp/panepals.md", "--", "sync-gh-issue", "https://github.com/o/r/issues/1"}, true},
		{[]string{"--", "sync-gh-issue"}, false},
		{[]string{"--", "sync-gh-issue", ""}, false},
		{[]string{"--", "sync-gh-issue", "--help"}, false},
		{[]string{"--", "sync-gh-issue", "https://github.com/o/r/issues/1", "extra"}, false},
		{[]string{"--", "heartbeat", "extra"}, false},
		{[]string{"--", "GitHub-Sync", "https://github.com/o/r/issues/1"}, false},
		{[]string{"--", "sh", "-c", "true"}, false},
		{[]string{"--every", "-1s", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, false},
		{[]string{"--config", "relative.md", "--", "heartbeat", "--from", "remote", "--to", "coordinator"}, false},
	} {
		_, err := parseDaemonArgs(tc.args)
		if (err == nil) != tc.ok {
			t.Errorf("args %q: error %v, want success %t", tc.args, err, tc.ok)
		}
	}
}

func TestHeartbeatRouteArgsSharedForms(t *testing.T) {
	for _, args := range [][]string{
		{"--from", "remote", "--to", "coordinator"},
		{"--to", "coordinator", "--from", "remote"},
		{"--from=remote", "--to=coordinator"},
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
		{"--from", "remote", "--to", ""},
		{"--from", "remote", "--to", "coordinator", "--to", "other"},
		{"--from", "remote", "--to", "coordinator", "--unknown"},
		{"--from", "remote", "--to", "coordinator", "extra"},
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

func TestDaemonNextDueRejectsOversizedScheduleResponse(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "panepals")
	script := "#!/bin/sh\ni=0\nwhile [ \"$i\" -lt 1000 ]; do printf 12345678; i=$((i+1)); done\n"
	if err := os.WriteFile(child, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := daemonNextDue(context.Background(), daemonOptions{Task: "heartbeat"})
	if err == nil || !strings.Contains(err.Error(), "exceeds 4096 bytes") {
		t.Fatalf("oversized schedule response: %v", err)
	}
}

func TestDaemonNextDueRebasesElapsedSchedule(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "panepals")
	script := "#!/bin/sh\nprintf '%s\\n' '{\"command\":\"heartbeat\",\"every\":\"1s\",\"next_due_at\":\"2000-01-01T00:00:00Z\"}'\n"
	if err := os.WriteFile(child, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	start := time.Now()
	due, err := daemonNextDue(context.Background(), daemonOptions{Task: "heartbeat"})
	if err != nil || due.Sub(start) < 900*time.Millisecond {
		t.Fatalf("elapsed schedule was not rebased by its interval: due=%v err=%v", due, err)
	}
}

func TestBoundedDaemonDuePreservesLaterScheduleAndClampsNearFuture(t *testing.T) {
	now := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name             string
		due, every, want time.Duration
	}{
		{"elapsed", -time.Second, time.Hour, time.Hour},
		{"future 50ms", 50 * time.Millisecond, time.Hour, time.Second},
		{"future 500ms", 500 * time.Millisecond, time.Hour, time.Second},
		{"exact minimum", time.Second, time.Hour, time.Second},
		{"later schedule", 2 * time.Second, time.Hour, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := boundedDaemonDue(now, now.Add(tc.due), tc.every)
			if !got.Equal(now.Add(tc.want)) {
				t.Fatalf("due=%v every=%v: got=%v want=%v", tc.due, tc.every, got, now.Add(tc.want))
			}
		})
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

func TestParseDaemonArgsCarriesGithubSyncArgv(t *testing.T) {
	url := "https://github.com/o/r/issues/1"
	options, err := parseDaemonArgs([]string{"--config", "/tmp/panepals.md", "--", "sync-gh-issue", url})
	if err != nil || options.Task != "sync-gh-issue" || len(options.Args) != 1 || options.Args[0] != url {
		t.Fatalf("options=%+v err=%v", options, err)
	}
	got := strings.Join(daemonChildArgs(options, "schedule-next"), " ")
	if got != "--config /tmp/panepals.md schedule-next sync-gh-issue "+url {
		t.Fatalf("schedule args: %q", got)
	}
	heartbeat, err := parseDaemonArgs([]string{"--", "heartbeat", "--from", "remote", "--to", "coordinator"})
	if err != nil || heartbeat.Task != "heartbeat" || len(heartbeat.Args) != 4 ||
		strings.Join(daemonChildArgs(heartbeat, "schedule-next"), " ") != "schedule-next heartbeat --from remote --to coordinator" {
		t.Fatalf("heartbeat options=%+v err=%v", heartbeat, err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--to", "coordinator", "--from", "remote"}, "schedule-next heartbeat --to coordinator --from remote"},
		{[]string{"--from=remote", "--to=coordinator"}, "schedule-next heartbeat --from=remote --to=coordinator"},
	} {
		options, err := parseDaemonArgs(append([]string{"--", "heartbeat"}, tc.args...))
		if err != nil || options.Task != "heartbeat" {
			t.Fatalf("heartbeat args=%q options=%+v err=%v", tc.args, options, err)
		}
		if got := strings.Join(daemonChildArgs(options, "schedule-next"), " "); got != tc.want {
			t.Fatalf("heartbeat forwarded args=%q want=%q", got, tc.want)
		}
	}
}

func TestDaemonPassesGithubSyncArgvToScheduleAndChild(t *testing.T) {
	t.Setenv(githubDaemonEnv, "")
	dir := t.TempDir()
	runs := filepath.Join(t.TempDir(), "argv")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$POSTMAN_TEST_RUNS"
if [ "$1" = schedule-next ]; then
  [ -z "$PANEPALS_INTERNAL_GITHUB_DAEMON" ] || exit 10
  printf '%s\n' '{"command":"sync-gh-issue","every":"5s","next_due_at":"2999-01-01T00:00:00Z"}'
else
  [ "$PANEPALS_INTERNAL_GITHUB_DAEMON" = 1 ] || exit 9
fi
`
	if err := os.WriteFile(filepath.Join(dir, "panepals"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POSTMAN_TEST_RUNS", runs)
	t.Setenv("PATH", dir)
	url := "https://github.com/o/r/issues/1"
	options, err := parseDaemonArgs([]string{"--", "sync-gh-issue", url})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := daemonNextDue(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	if err := daemonRunChild(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(runs)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "schedule-next sync-gh-issue "+url+"\nsync-gh-issue "+url+"\n" {
		t.Fatalf("child argv: %q", got)
	}
}

func TestDaemonNextDueRejectsOtherTaskScheduleResponse(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' '{\"command\":\"heartbeat\",\"every\":\"5s\",\"next_due_at\":\"2999-01-01T00:00:00Z\"}'\n"
	if err := os.WriteFile(filepath.Join(dir, "panepals"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := daemonNextDue(context.Background(), daemonOptions{Task: "sync-gh-issue", Args: []string{"https://github.com/o/r/issues/1"}})
	if err == nil || !strings.Contains(err.Error(), "invalid schedule-next response") {
		t.Fatalf("mismatched command accepted: %v", err)
	}
}

func TestScheduleNextReadsEachTaskDefault(t *testing.T) {
	base := "---\ninterface_node: worker\ndaemon:\n  defaults:\n%s---\n## `edges`\n```mermaid\ngraph LR\nworker --- approver\n```\n## `worker`\nWorker instructions\n## `approver`\nApprover instructions\n"
	both := "    sync-gh-issue:\n      every: 7s\n    heartbeat:\n      every: 30m\n      body: hello\n"
	run := func(content string, args ...string) (scheduleResult, error) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "panepals.md")
		if err := os.WriteFile(path, []byte(strings.Replace(base, "%s", content, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stdout
		os.Stdout = writer
		runErr := RunScheduleNext(append([]string{"--config", path}, args...))
		os.Stdout = old
		_ = writer.Close()
		out, _ := io.ReadAll(reader)
		var result scheduleResult
		if runErr == nil {
			if err := json.Unmarshal(out, &result); err != nil {
				t.Fatalf("response %q: %v", out, err)
			}
		}
		return result, runErr
	}
	url := "https://github.com/o/r/issues/1"
	if got, err := run(both, "sync-gh-issue", url); err != nil || got.Command != "sync-gh-issue" || got.Every != "7s" {
		t.Fatalf("sync-gh-issue: %+v %v", got, err)
	}
	if got, err := run(both, "heartbeat", "--from", "worker", "--to", "approver"); err != nil || got.Command != "heartbeat" || got.Every != "30m" {
		t.Fatalf("heartbeat: %+v %v", got, err)
	}
	if got, err := run(both, "heartbeat", "--to", "approver", "--from", "worker"); err != nil || got.Command != "heartbeat" || got.Every != "30m" {
		t.Fatalf("heartbeat reversed: %+v %v", got, err)
	}
	if got, err := run(both, "heartbeat", "--from=worker", "--to=approver"); err != nil || got.Command != "heartbeat" || got.Every != "30m" {
		t.Fatalf("heartbeat equals: %+v %v", got, err)
	}
	if _, err := run(both, "heartbeat", "--to", "worker"); err == nil {
		t.Fatal("legacy heartbeat schedule accepted")
	}
	if _, err := run("    heartbeat:\n      every: 30m\n      body: hello\n", "sync-gh-issue", url); err == nil || !strings.Contains(err.Error(), "sync-gh-issue interval is absent") {
		t.Fatalf("absent sync-gh-issue default: %v", err)
	}
	if _, err := run("    sync-gh-issue:\n      every: 7s\n", "heartbeat", "--from", "worker", "--to", "approver"); err == nil || !strings.Contains(err.Error(), "heartbeat interval is absent") {
		t.Fatalf("absent heartbeat default: %v", err)
	}
	if _, err := run("    sync-gh-issue:\n      every: 500ms\n", "sync-gh-issue", url); err == nil {
		t.Fatal("below one second accepted")
	}
	for _, args := range [][]string{{"sync-gh-issue"}, {"sync-gh-issue", ""}, {"heartbeat", url}, {"sh"}, {}} {
		if _, err := run(both, args...); err == nil {
			t.Fatalf("args %q accepted", args)
		}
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
	content := "---\ninterface_node: coordinator\ndaemon:\n  defaults:\n    heartbeat:\n      every: 30m\n      body: check\n    sync-gh-issue:\n      every: 5m\n---\n## `edges`\n```mermaid\ngraph LR\ncoordinator --- worker\ncoordinator --- helper\n```\n## `coordinator`\nCoordinator\n## `worker`\nWorker\n## `helper`\nHelper\n"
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
	if pane, role, err := selectPane("sync-gh-issue"); err != nil || pane != interfacePane || role != "coordinator" {
		t.Fatalf("sync-gh-issue caller: %s %s %v", pane, role, err)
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
		{"sync-gh-issue", interfacePane, "coordinator"},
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
		if tc.task == "sync-gh-issue" {
			args = append(args, "https://github.com/o/r/issues/1")
			startupLine = "startup caller " + tc.role + " pane " + tc.pane
		} else {
			args = append(args, "--from", "worker", "--to", "coordinator")
		}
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
	if pane, role, err := selectPane("sync-gh-issue"); err == nil || pane != "" || role != "" {
		t.Fatalf("duplicate interface panes bypassed verification: %s %s %v", pane, role, err)
	}
}
