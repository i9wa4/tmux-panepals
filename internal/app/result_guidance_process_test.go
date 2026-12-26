package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPostOperationGuidanceNativeMailAndExecution(t *testing.T) {
	f := newPublicApprovalFixture(t)
	for _, body := range []string{"first required request", "second required request"} {
		if result, err := f.run(f.peer, body, "send-heredoc", "--config", f.config, "--to", "worker"); err != nil || !result.Success {
			t.Fatal("peer send", result, err)
		}
	}
	sent, err := f.run(f.worker, "own request", "send-heredoc", "--config", f.config, "--to", "peer")
	if err != nil || !sent.Success || sent.Self.UnreadCount == nil || *sent.Self.UnreadCount != 2 ||
		sent.Self.InboundCount == nil || *sent.Self.InboundCount != 2 || sent.Self.OutboundCount == nil || *sent.Self.OutboundCount != 1 ||
		!strings.Contains(sent.Instruction, "panepals pop") || !strings.Contains(sent.Instruction, "Received requests lack exact reply references") ||
		strings.Contains(sent.Instruction, "Sent requests lack exact reply references") {
		t.Fatal("mixed post-send guidance", sent, err)
	}
	for remaining := 1; remaining >= 0; remaining-- {
		claimed, err := f.run(f.worker, "", "pop", "--config", f.config)
		if err != nil || !claimed.Success || claimed.MarkdownPath == nil || claimed.Self.UnreadCount == nil || *claimed.Self.UnreadCount != remaining {
			t.Fatal("claimed POP", claimed, err)
		}
		if _, err := os.ReadFile(*claimed.MarkdownPath); err != nil || !strings.HasPrefix(claimed.Instruction, "Read the complete file") {
			t.Fatal("archive-first guidance", claimed, err)
		}
		if remaining > 0 && !strings.Contains(claimed.Instruction, "Remaining unread messages after this POP: 1") {
			t.Fatal("remaining POP guidance", claimed)
		}
		request := readProtocolArchive(t, *claimed.MarkdownPath)
		if remaining == 0 {
			empty, err := f.run(f.worker, "", "pop", "--config", f.config)
			if err != nil || !empty.Success || empty.MarkdownPath != nil || empty.Self.InboundCount == nil || *empty.Self.InboundCount != 1 ||
				!strings.Contains(empty.Instruction, "Received requests lack exact reply references") || strings.Contains(empty.Instruction, "panepals pop") {
				t.Fatal("empty POP lost claimed reply obligation or suggested another POP", empty, err)
			}
		}
		replied, err := f.run(f.worker, "substantive result", "send-heredoc", "--config", f.config, "--to", request.ID)
		if err != nil || !replied.Success {
			t.Fatal("exact response", replied, err)
		}
		if remaining > 0 && !strings.Contains(replied.Instruction, "panepals pop") {
			t.Fatal("reply did not surface remaining unread", replied)
		}
	}
	empty, err := f.run(f.worker, "", "pop", "--config", f.config)
	if err != nil || !empty.Success || empty.MarkdownPath != nil || empty.Instruction != "" {
		t.Fatal("empty POP urged another action", empty, err)
	}
	f.writeConfig(false)
	if result, err := f.run(f.peer, "new required request", "send-heredoc", "--config", f.config, "--to", "worker"); err != nil || !result.Success {
		t.Fatal("peer send before execution", result, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.worker, "execute-heredoc", "--config", f.config, "--reason", "verify output streams")
	cmd.Stdin = strings.NewReader("printf child-stdout; printf child-stderr >&2")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil || stdout.String() != "child-stdout" {
		t.Fatal("execution stream/exit", stdout.String(), stderr.String(), err)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	var execution protocolOutput
	if len(lines) == 0 || json.Unmarshal([]byte(lines[len(lines)-1]), &execution) != nil ||
		!execution.Success || execution.Executed == nil || !*execution.Executed ||
		!strings.Contains(execution.Instruction, "panepals pop") ||
		!strings.Contains(stderr.String(), "child-stderr") {
		t.Fatal("execution final JSON or guidance", stderr.String(), execution)
	}
	failed := f.child(ctx, f.worker, "execute-heredoc", "--config", f.config, "--reason", "verify child exit")
	failed.Stdin = strings.NewReader("printf failed-stdout; exit 7")
	stdout.Reset()
	stderr.Reset()
	failed.Stdout, failed.Stderr = &stdout, &stderr
	if err := failed.Run(); err == nil || stdout.String() != "failed-stdout" {
		t.Fatal("child exit propagation", stdout.String(), stderr.String(), err)
	}
	lines = strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if json.Unmarshal([]byte(lines[len(lines)-1]), &execution) != nil || execution.Success || execution.ExitCode == nil || *execution.ExitCode != 7 ||
		!strings.Contains(execution.Instruction, "panepals pop") {
		t.Fatal("failed execution result", stderr.String(), execution)
	}
}

func TestPostOperationGuidanceTypedDecisions(t *testing.T) {
	for _, approve := range []bool{true, false} {
		name := "decline"
		if approve {
			name = "approve"
		}
		t.Run(name, func(t *testing.T) {
			f := newPublicApprovalFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := f.execution(ctx, "printf decision-test")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			request := f.waitRequest()
			f.claimRequest(request)
			if result, err := f.run(f.worker, "another ordinary request", "send-heredoc", "--config", f.config, "--to", "peer"); err != nil || !result.Success {
				t.Fatal("send while execution waits", result, err)
			}
			decision, err := f.decide(request, approve)
			if err != nil || !decision.Success || decision.Self.UnreadCount == nil || *decision.Self.UnreadCount != 1 ||
				!strings.Contains(decision.Instruction, "panepals pop") || strings.Contains(decision.Instruction, "Sent requests lack exact reply references") {
				t.Fatal("typed decision guidance", decision, err)
			}
			_ = cmd.Wait()
			if ctx.Err() != nil {
				t.Fatal("execution did not receive exact decision", stderr.String())
			}
		})
	}
}
