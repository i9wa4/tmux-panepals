package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDaemonPublicChildStreamsAndExit(t *testing.T) {
	f := newPublicApprovalFixture(t)
	f.tmux("select-pane", "-t", f.worker, "-T", "coordinator")
	f.tmux("select-pane", "-t", f.peer, "-T", "messenger")
	dir := t.TempDir()
	child := filepath.Join(dir, "panepals")
	script := "#!/bin/sh\nprintf 'out<>$\\n'\nprintf 'err\\r\\n' >&2\nexit 7\n"
	if err := os.WriteFile(child, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PANEPALS_CONFIG", "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.peer, "daemon", "--every", "1s", "--", "heartbeat")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("exit=%v stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	startup := "panepals daemon: startup caller messenger pane " + f.peer + "\n"
	if stdout.String() != "out<>$\n" || !strings.HasPrefix(stderr.String(), startup) || strings.TrimPrefix(stderr.String(), startup) != "err\r\n" {
		t.Fatalf("child streams changed: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}
