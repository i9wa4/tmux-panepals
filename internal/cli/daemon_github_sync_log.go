package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// daemonGithubSyncLog writes one timestamped operator event per child line.
// It is used only by the foreground github-sync daemon; the standalone
// command keeps its machine-readable output.
type daemonGithubSyncLog struct {
	out     io.Writer
	level   string
	mu      sync.Mutex
	pending string
	lines   int
}

func newDaemonGithubSyncLog(out io.Writer, level string) *daemonGithubSyncLog {
	return &daemonGithubSyncLog{out: out, level: level}
}

func (l *daemonGithubSyncLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending += string(p)
	for i := strings.IndexByte(l.pending, '\n'); i >= 0; i = strings.IndexByte(l.pending, '\n') {
		if err := l.line(strings.TrimSuffix(l.pending[:i], "\r")); err != nil {
			return 0, err
		}
		l.pending = l.pending[i+1:]
	}
	return len(p), nil
}

func (l *daemonGithubSyncLog) Flush() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pending == "" {
		return nil
	}
	err := l.line(l.pending)
	l.pending = ""
	return err
}

func (l *daemonGithubSyncLog) Lines() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lines
}

func (l *daemonGithubSyncLog) line(message string) error {
	if message == "" {
		return nil
	}
	if l.level == "INFO" {
		var result struct {
			Delivered *int `json:"delivered"`
			Posted    *int `json:"posted"`
		}
		if json.Unmarshal([]byte(message), &result) == nil && result.Delivered != nil && result.Posted != nil {
			message = fmt.Sprintf("delivered=%d posted=%d", *result.Delivered, *result.Posted)
		}
	}
	level := l.level
	message = strings.TrimPrefix(message, "panepals: ")
	message = strings.TrimPrefix(message, "sync-gh-issue: ")
	message = strings.TrimPrefix(message, "sync-gh-issue ")
	if level == "ERROR" && strings.HasPrefix(message, "skipped until ") {
		level = "WARN"
	}
	if err := writeSyncLog(l.out, level, "sync-gh-issue", message); err != nil {
		return err
	}
	l.lines++
	return nil
}

type daemonLoggedError struct{ error }

func (e daemonLoggedError) ExitCode() int {
	var coder interface{ ExitCode() int }
	if errors.As(e.error, &coder) {
		return coder.ExitCode()
	}
	return 1
}

func (daemonLoggedError) Reported() bool  { return true }
func (e daemonLoggedError) Unwrap() error { return e.error }

func writeSyncLog(out io.Writer, level, command, message string) error {
	_, err := fmt.Fprintf(out, "%s %s %s %s\n", time.Now().Local().Format("2006-01-02T15:04:05-07:00"), level, command, message)
	return err
}
