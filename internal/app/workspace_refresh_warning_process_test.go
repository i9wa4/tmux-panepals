package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspacePopAndOtherResultsSurviveRefreshTimeout(t *testing.T) {
	for _, op := range []string{"send", "pop", "execute", "failed exit"} {
		t.Run(op, func(t *testing.T) {
			f := newPublicApprovalFixture(t)
			f.writeConfig(false)
			args := []string{"send-heredoc", "--config", f.config, "--to", "peer"}
			body := "test supplemental status warning"
			var id string
			switch op {
			case "pop":
				sent, err := f.run(f.peer, body, "send-heredoc", "--config", f.config, "--to", "worker")
				if err != nil || !sent.Success {
					t.Fatal(sent, err)
				}
				id = f.sent("peer", body).ID
				args = []string{"pop", "--config", f.config}
				body = ""
			case "execute", "failed exit":
				args = []string{"execute-heredoc", "--config", f.config, "--reason", "verify the exit status survives a refresh timeout"}
				body = "exit 0\n"
				if op == "failed exit" {
					body = "exit 7\n"
				}
			}

			// Stall only the supplemental server enumeration. Subsequent tmux
			// reads fail independently so the caller summary cannot supply counts.
			real, err := exec.LookPath("tmux")
			if err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			shim := `#!/bin/sh
case "$*" in
  *panepals-status-server*) : > "$HOME/refresh-started"; exec sleep 30 ;;
esac
if test -f "$HOME/refresh-started"; then exit 1; fi
exec "$REAL_TMUX" "$@"
`
			if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(shim), 0o700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := f.child(ctx, f.worker, args...)
			cmd.Env = append(cmd.Env, "REAL_TMUX="+real, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.Stdin = strings.NewReader(body)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err = cmd.Run()
			failed := op == "failed exit"
			if (err != nil) != failed || !strings.Contains(stderr.String(), "context deadline exceeded") || !strings.Contains(stderr.String(), "Do not retry because of this warning") {
				t.Fatal(err, stderr.String())
			}
			var got protocolOutput
			if args[0] == "execute-heredoc" {
				got = decodeExecutionOutput(t, stderr.Bytes())
				want := 0
				if failed {
					want = 7
				}
				if got.Executed == nil || !*got.Executed || got.ExitCode == nil || *got.ExitCode != want {
					t.Fatal(got)
				}
			} else if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatal(err, stdout.String())
			}
			if got.Success == failed || got.Self.UnreadCount != nil || got.Self.InboundCount != nil || got.Self.OutboundCount != nil || got.Self.Reason == "" {
				t.Fatal(got)
			}
			if op == "pop" {
				if got.MarkdownPath == nil || got.MessageID != id || readProtocolArchive(t, *got.MarkdownPath).ID != id || !strings.HasPrefix(got.Instruction, "Read the complete file") || strings.Contains(got.Instruction, "pop` again") {
					t.Fatal(got)
				}
			} else if got.Instruction != "" {
				t.Fatal(got)
			}
			if op == "send" {
				sent := f.sent("worker", body)
				delivered := readProtocolArchive(t, filepath.Join(f.box("peer", "inbox"), sent.ID+".md"))
				if delivered.ID != sent.ID || delivered.Body != body {
					t.Fatal("delivery changed during refresh", delivered)
				}
			}
		})
	}
}
