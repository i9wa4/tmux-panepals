package adapter

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
)

func TestReadHeartbeatTrustedSnapshotAndCase(t *testing.T) {
	dir := t.TempDir()
	lower := filepath.Join(dir, "heartbeat.md")
	upper := filepath.Join(dir, config.HeartbeatFilename)
	const input = "---\ninterval: 15m\n---\n\n\nexact prompt\n\n"
	if err := os.WriteFile(lower, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(upper); errors.Is(err, os.ErrNotExist) {
		if _, err := ReadHeartbeat(upper); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("lowercase-only file enabled scheduling: %v", err)
		}
	} else {
		t.Log("case-insensitive filesystem aliases the two names; require the lowercase-only control on a case-sensitive host")
	}
	if err := os.Remove(lower); err != nil {
		t.Fatal(err)
	}
	managed := filepath.Join(dir, "managed-store-object")
	if err := os.WriteFile(managed, []byte(input), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(managed, upper); err != nil {
		t.Fatal(err)
	}
	read := func(managedLink bool) {
		t.Helper()
		snapshot, err := ReadHeartbeat(upper)
		if err != nil && managedLink {
			logHeartbeatFixtureCustody(t, dir, upper, managed)
		}
		if err != nil || snapshot.Interval != 15*time.Minute || snapshot.Body != "\nexact prompt\n\n" || len(snapshot.Commands) != 0 {
			t.Fatalf("wrong snapshot: %+v %v", snapshot, err)
		}
	}
	read(true)
	if err := os.Remove(managed); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadHeartbeat(upper); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dangling managed link was treated as absent: %v", err)
	}
	if err := os.Remove(upper); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upper, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	read(false)
	if err := os.Chmod(upper, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadHeartbeat(upper); err == nil {
		t.Fatal("world-writable heartbeat was accepted")
	}
}

func logHeartbeatFixtureCustody(t *testing.T, dir, link, target string) {
	t.Helper()
	tempRoot := filepath.Clean(os.TempDir())
	rel, err := filepath.Rel(tempRoot, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		logHeartbeatFixtureRejection(t, "fixture", nil)
		return
	}
	physical, ok := traceHeartbeatFixtureDirectory(t, tempRoot, dir, os.Lstat)
	if !ok {
		return
	}
	physicalLink := filepath.Join(physical, filepath.Base(link))
	info, err := os.Lstat(physicalLink)
	if err != nil || !ownedHeartbeatInfo(info) || info.Mode()&os.ModeSymlink == 0 {
		logHeartbeatFixtureRejection(t, "fixture", info)
		return
	}
	text, err := os.Readlink(physicalLink)
	if err != nil || text != target {
		logHeartbeatFixtureRejection(t, "fixture", info)
		return
	}
	info, err = os.Lstat(filepath.Join(physical, filepath.Base(target)))
	if err != nil || !trustedHeartbeatInfo(info) || !info.Mode().IsRegular() {
		logHeartbeatFixtureRejection(t, "fixture", info)
	}
}

func traceHeartbeatFixtureDirectory(t *testing.T, tempRoot, dir string, lstat func(string) (os.FileInfo, error)) (string, bool) {
	t.Helper()
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || dir == "/" {
		logHeartbeatFixtureRejection(t, "fixture", nil)
		return "", false
	}
	components := strings.Split(dir[1:], "/")
	if len(components) > 30 {
		logHeartbeatFixtureRejection(t, "fixture", nil)
		return "", false
	}
	physical, lexical := "/", "/"
	rootInfo, err := lstat(physical)
	if err != nil || !trustedHeartbeatDirectory(rootInfo, true) {
		logHeartbeatFixtureRejection(t, "root", rootInfo)
		return "", false
	}
	for index, component := range components {
		physical = filepath.Join(physical, component)
		lexical = filepath.Join(lexical, component)
		stage := "fixture"
		if lexical == tempRoot || strings.HasPrefix(tempRoot, lexical+"/") {
			stage = "temp"
		}
		ancestor := index < len(components)-1
		info, err := lstat(physical)
		if err == nil && trustedHeartbeatDirectory(info, ancestor) {
			continue
		}
		if err != nil || runtime.GOOS != "darwin" || index != 0 || (component != "tmp" && component != "var") ||
			!ownedHeartbeatInfo(info) || info.Mode()&os.ModeSymlink == 0 {
			logHeartbeatFixtureRejection(t, stage, info)
			return "", false
		}
		// Darwin exposes these fixed roots as aliases; do not walk any other link.
		canonical := filepath.Join("/private", component)
		text, err := os.Readlink(physical)
		if err != nil || (text != canonical && text != "private/"+component) {
			logHeartbeatFixtureRejection(t, stage, info)
			return "", false
		}
		info, err = lstat("/private")
		if err != nil || !trustedHeartbeatDirectory(info, true) {
			logHeartbeatFixtureRejection(t, stage, info)
			return "", false
		}
		info, err = lstat(canonical)
		if err != nil || !trustedHeartbeatDirectory(info, ancestor) {
			logHeartbeatFixtureRejection(t, stage, info)
			return "", false
		}
		physical = canonical
	}
	return physical, true
}

func logHeartbeatFixtureRejection(t *testing.T, stage string, info os.FileInfo) {
	t.Helper()
	if info == nil {
		t.Logf("heartbeat custody rejected: %s owner=unavailable mode=unavailable sticky=unavailable", stage)
		return
	}
	owner := "unavailable"
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		switch {
		case stat.Uid == 0:
			owner = "root"
		case stat.Uid == uint32(os.Geteuid()):
			owner = "effective-user"
		default:
			owner = "other"
		}
	}
	t.Logf("heartbeat custody rejected: %s owner=%s mode=%04o sticky=%t", stage, owner, info.Mode().Perm(), info.Mode()&os.ModeSticky != 0)
}

func TestHeartbeatFixtureCustodyStopsBeforeUnexpectedLink(t *testing.T) {
	fixture := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "sentinel"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(fixture, "redirect")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	var lookups []string
	lstat := func(path string) (os.FileInfo, error) {
		lookups = append(lookups, path)
		return os.Lstat(path)
	}
	if _, ok := traceHeartbeatFixtureDirectory(t, filepath.Clean(os.TempDir()), filepath.Join(link, "sentinel"), lstat); ok {
		t.Fatal("unexpected redirect accepted")
	}
	if len(lookups) == 0 || filepath.Base(lookups[len(lookups)-1]) != "redirect" {
		t.Fatal("walk did not stop at the unexpected redirect")
	}
	for _, path := range lookups {
		if path == outside || filepath.Dir(path) == outside || filepath.Base(path) == "sentinel" {
			t.Fatal("walk looked up a path beyond the redirect")
		}
	}
}

func TestCollectHeartbeatMixedOutcomesAndCredentialBoundary(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	shebang := "#!" + bash + "\n"
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("SLACK_APP_TOKEN", "synthetic-app")
	t.Setenv("SLACK_BOT_TOKEN", "synthetic-bot")
	t.Setenv("SLACK_WEBHOOK_URL", "synthetic-url")
	t.Setenv("BACKLOG_CWD", filepath.Join(dir, "backlog"))
	files := map[string]string{
		"system-load":    shebang + "printf 'system load'",
		"backlog-status": shebang + "[ -z \"$SLACK_APP_TOKEN$SLACK_BOT_TOKEN$SLACK_WEBHOOK_URL\" ] && [ -n \"$BACKLOG_CWD\" ] && printf 'backlog'",
		"failure":        shebang + "printf 'private stderr' >&2\nexit 7",
		"unstartable":    "#!/nonexistent-interpreter\n",
		"overflow":       shebang + "while :; do printf '0123456789abcdef' >&2; done",
		"slow":           shebang + "while :; do :; done",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var diagnostics []string
	collect := func(commands ...string) string {
		t.Helper()
		body, err := collectHeartbeat(t.Context(), config.Heartbeat{Commands: commands, Body: "prompt\n"}, dir, 2*time.Second,
			func(reason string) { diagnostics = append(diagnostics, reason) })
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	if got := collect(); got != "prompt\n" || len(diagnostics) != 0 {
		t.Fatalf("empty list: %q %v", got, diagnostics)
	}
	if got := collect("missing"); got != "prompt\n" || !slices.Equal(diagnostics, []string{"heartbeat executable unavailable: missing"}) {
		t.Fatalf("all missing: %q %v", got, diagnostics)
	}
	diagnostics = nil
	got := collect("system-load", "missing", "failure", "unstartable", "overflow", "backlog-status")
	want := "prompt\n\n\n## system-load\n\nsystem load\n\n## failure\n\nFailed: exit status 7." +
		"\n\n## unstartable\n\nFailed: could not start executable." +
		"\n\n## overflow\n\nFailed: stream limit exceeded; output was truncated." +
		"\n\n## backlog-status\n\nbacklog"
	if got != want || !slices.Equal(diagnostics, []string{
		"heartbeat executable unavailable: missing",
		"heartbeat executable failure: Failed: exit status 7.",
		"heartbeat executable unstartable: Failed: could not start executable.",
		"heartbeat executable overflow: Failed: stream limit exceeded; output was truncated.",
	}) {
		t.Fatalf("mixed results: %q %v", got, diagnostics)
	}
	if got := collect("failure", "unstartable"); !strings.Contains(got, "exit status 7") || !strings.Contains(got, "could not start") {
		t.Fatalf("all actual failures lost: %q", got)
	}
	slow, err := collectHeartbeat(t.Context(), config.Heartbeat{Commands: []string{"slow"}, Body: "prompt\n"}, dir, 150*time.Millisecond,
		func(reason string) { diagnostics = append(diagnostics, reason) })
	if err != nil || !strings.HasSuffix(slow, "Failed: command timed out.") ||
		!slices.Contains(diagnostics, "heartbeat executable slow: Failed: command timed out.") {
		t.Fatalf("bounded timeout: %q %v", slow, err)
	}
	if got := collect("system-load"); !strings.HasSuffix(got, "system load") {
		t.Fatalf("next occurrence did not run: %q", got)
	}
}

func TestHeartbeatCommandCustodyChecksLookupAndInterpreter(t *testing.T) {
	private := t.TempDir()
	real := filepath.Join(private, "managed")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	native := filepath.Join(real, "collector")
	if err := os.WriteFile(native, []byte("#!/bin/sh\nprintf ok\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(private, "profile")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if got, ok := findHeartbeatCommand("collector", heartbeatCommandPaths(link)); !ok || filepath.Base(got) != "collector" {
		t.Fatalf("managed link resolution: %q %v", got, ok)
	}
	shared := filepath.Join(private, "shared")
	if err := os.Mkdir(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shared, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(shared, "profile")); err != nil {
		t.Fatal(err)
	}
	if dirs := heartbeatCommandPaths(filepath.Join(shared, "profile") + ":" + shared); len(dirs) != 0 {
		t.Fatalf("accepted writable shared lookup: %v", dirs)
	}
	if err := os.Symlink(filepath.Join(shared, "profile", "collector"), filepath.Join(real, "via-shared")); err != nil {
		t.Fatal(err)
	}
	if _, ok := findHeartbeatCommand("via-shared", []string{real}); ok {
		t.Fatal("accepted an executable link through a writable ancestor")
	}
	if err := os.WriteFile(filepath.Join(real, "indirect"), []byte("#!/usr/bin/env sh\nprintf wrong\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if executable, ok := findHeartbeatCommand("indirect", []string{real}); !ok || verifiedHeartbeatExecutable(executable, true) {
		t.Fatal("accepted a PATH-resolved shebang")
	}
}

func TestMain(m *testing.M) {
	if os.Getenv(HeartbeatCommandWorkerEnv) == "1" {
		if len(os.Args) != 4 || RunHeartbeatCommandWorker(os.Args[3]) != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestHeartbeatCommandGroupStopsDescendantsBeforeReturning(t *testing.T) {
	cases := []struct {
		name    string
		leader  string
		failure string
		timeout time.Duration
		cancel  bool
	}{
		{"success", "printf done", "", 2 * time.Second, false},
		{"exit", "exit 7", "Failed: exit status 7.", 2 * time.Second, false},
		{"timeout", "/bin/sleep 6", "Failed: command timed out.", 2 * time.Second, false},
		{"cancel", "/bin/sleep 3", "Failed: command did not complete.", 2 * time.Second, true},
	}
	for _, run := range cases {
		t.Run(run.name, func(t *testing.T) {
			dir, err := trustedHeartbeatPath(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			script := filepath.Join(dir, "collector")
			// The child inherits both capture pipes. Its delayed write proves
			// whether group-owned descendants were allowed to outlive teardown.
			childDelay := "0.5"
			markerWindow := 650 * time.Millisecond
			if run.name == "timeout" {
				childDelay, markerWindow = "3", 3200*time.Millisecond
			}
			body := "#!/bin/sh\n(/bin/sleep " + childDelay + "; printf escaped > escaped) &\nprintf started > started\n" + run.leader + "\n"
			if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if run.cancel {
				go func() {
					for ctx.Err() == nil {
						if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
							cancel()
							return
						}
						time.Sleep(5 * time.Millisecond)
					}
				}()
			}
			out, failure := runHeartbeatCommand(ctx, script, dir, HeartbeatWorkerEnvironment(), run.timeout)
			if failure != run.failure || (run.name == "success" && out != "done") {
				t.Fatalf("group teardown result: %q %q", out, failure)
			}
			started, err := os.Stat(filepath.Join(dir, "started"))
			if err != nil {
				t.Fatalf("fixture leader did not start: %v", err)
			}
			// Keep the owned directory until the delayed marker is checked.
			time.Sleep(time.Until(started.ModTime().Add(markerWindow)))
			if _, err := os.Stat(filepath.Join(dir, "escaped")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("group descendant survived teardown: %v", err)
			}
		})
	}
}

func TestHeartbeatCommandRejectsAmbiguousShebangsBeforeLaunch(t *testing.T) {
	dir, err := trustedHeartbeatPath(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, shebang string }{
		{"argument", "#!/bin/sh -e\n"},
		{"leading-space", "#! /bin/sh\n"},
		{"tab", "#!/bin/sh\t\n"},
		{"unicode-space", "#!/bin/sh\u00a0\n"},
		{"carriage-return", "#!/bin/sh\r\n"},
		{"nul", "#!/bin/sh\x00\n"},
		{"too-long", "#!/bin/" + strings.Repeat("a", 125) + "\n"},
		{"unterminated", "#!/bin/sh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name)
			if err := os.WriteFile(path, []byte(tc.shebang), 0o700); err != nil {
				t.Fatal(err)
			}
			if verifiedHeartbeatExecutable(path, true) {
				t.Fatal("accepted unsupported interpreter header")
			}
		})
	}
}
