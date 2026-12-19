package cli

import (
	"bytes"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestDaemonLoggedErrorPreservesSchedulerExitCode(t *testing.T) {
	child := exec.Command("sh", "-c", "exit 7").Run()
	if child == nil {
		t.Fatal("silent child unexpectedly succeeded")
	}
	wrapped := daemonLoggedError{child}
	if wrapped.ExitCode() != 7 || !wrapped.Reported() {
		t.Fatalf("lost silent scheduler exit: %v", wrapped)
	}
	var exit *exec.ExitError
	if !errors.As(wrapped, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("lost wrapped error identity: %v", wrapped)
	}
	if got := (daemonLoggedError{errors.New("ordinary startup failure")}).ExitCode(); got != 1 {
		t.Fatalf("ordinary failure exit code: %d", got)
	}
}

func TestDaemonGithubSyncLogLines(t *testing.T) {
	var out bytes.Buffer
	log := newDaemonGithubSyncLog(&out, "INFO")
	for _, part := range []string{`{"delivered":1,`, `"posted":0}` + "\n", "other", " event"} {
		if _, err := log.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Flush(); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 || log.Lines() != 2 {
		t.Fatalf("line count: %q", out.String())
	}
	pattern := regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d INFO sync-gh-issue `)
	for _, line := range lines {
		if !pattern.MatchString(line) {
			t.Fatalf("missing numeric-offset timestamp: %q", line)
		}
	}
	if !strings.HasSuffix(lines[0], "delivered=1 posted=0") || !strings.HasSuffix(lines[1], "other event") {
		t.Fatalf("event text: %q", out.String())
	}
}

func TestDaemonGithubSyncLogWarningAndError(t *testing.T) {
	var out bytes.Buffer
	log := newDaemonGithubSyncLog(&out, "ERROR")
	_, _ = log.Write([]byte("sync-gh-issue: skipped until 2026-12-19T11:00:00Z (HTTP 500 from GitHub)\nfailed to parse Issue\n"))
	if got := out.String(); !strings.Contains(got, " WARN sync-gh-issue skipped until 2026-12-19T11:00:00Z (HTTP 500 from GitHub)\n") ||
		!strings.Contains(got, " ERROR sync-gh-issue failed to parse Issue\n") {
		t.Fatalf("wrong severity: %q", got)
	}
}
