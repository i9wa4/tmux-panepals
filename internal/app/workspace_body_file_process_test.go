package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestPublicSendBodyFileExactReply(t *testing.T) {
	f := newPublicApprovalFixture(t)
	body := " first line\n`literal` $HOME\n日本語\n"
	path := filepath.Join(f.home, "message.md")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	sent, err := f.run(f.worker, "ignored stdin", "send", "--to", "peer", "--body-file", path)
	if err != nil || !sent.Success {
		t.Fatal(sent, err)
	}
	pop, err := f.run(f.peer, "", "pop")
	if err != nil || pop.MarkdownPath == nil {
		t.Fatal(pop, err)
	}
	request := readProtocolArchive(t, *pop.MarkdownPath)
	raw, err := os.ReadFile(*pop.MarkdownPath)
	if err != nil || !bytes.Contains(raw, []byte("panepals send --to "+request.ID+" --body-file ")) || bytes.Contains(raw, []byte("POSTMAN_BODY")) {
		t.Fatal("archive lacks the file reply example", err)
	}
	if request.Body != body || request.ID != f.sent("worker", body).ID {
		t.Fatal(request)
	}
	reply := "exact reply without final newline"
	if err := os.WriteFile(path, []byte(reply), 0o600); err != nil {
		t.Fatal(err)
	}
	sent, err = f.run(f.peer, "", "send", "--to", request.ID, "--body-file", path)
	if err != nil || !sent.Success {
		t.Fatal(sent, err)
	}
	pop, err = f.run(f.worker, "", "pop")
	if err != nil || pop.MarkdownPath == nil {
		t.Fatal(pop, err)
	}
	answer := readProtocolArchive(t, *pop.MarkdownPath)
	if answer.ID != f.sent("peer", reply).ID || answer.Body != reply || len(answer.Replies) != 1 || answer.Replies[0].MessageID != request.ID {
		t.Fatal(answer)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != reply {
		t.Fatal("body file changed", err)
	}
}

func TestPublicBodyFileInputRefusedBeforeOperation(t *testing.T) {
	f := newPublicApprovalFixture(t)
	override := filepath.Join(f.home, "allowed")
	if err := os.Mkdir(override, 0o700); err != nil {
		t.Fatal(err)
	}
	baseline, err := os.ReadFile(f.config)
	if err != nil {
		t.Fatal(err)
	}
	yamlPath, err := json.Marshal(override)
	if err != nil {
		t.Fatal(err)
	}
	frontmatter := "---\nbody_file_dirs: [" + string(yamlPath) + "]\n---\n"
	if err := os.WriteFile(f.config, append([]byte(frontmatter), baseline...), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(f.home, "outside.md")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"send", "--body-file", outside},
		{"send", "--to", "peer"},
		{"send", "--to", "peer", "--body-file", outside},
	} {
		if out, err := f.run(f.worker, "stdin body", args...); err == nil || out.Success {
			t.Fatal(args, out, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.worker, "execute", "--reason", "file required")
	cmd.Stdin = strings.NewReader("printf must-not-run")
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Run(); err == nil || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
	if result := decodeExecutionOutput(t, diagnostic.Bytes()); result.Success || result.Executed == nil || *result.Executed || !strings.Contains(result.Reason, "--body-file") {
		t.Fatal(result)
	}
	if _, err := os.Stat(f.stateRoot()); !os.IsNotExist(err) {
		t.Fatal("invalid input initialized state", err)
	}
	allowed := filepath.Join(override, "valid.md")
	if err := os.WriteFile(allowed, []byte("allowed override"), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := f.run(f.worker, "", "send", "--to", "peer", "--body-file", allowed); err != nil || !result.Success {
		t.Fatal(result, err)
	}
}

func TestPublicExecuteBodyFileBindsExactApproval(t *testing.T) {
	f := newPublicApprovalFixture(t)
	path := filepath.Join(f.home, "command.md")
	marker := filepath.Join(f.home, "executed")
	source := "printf x >> " + launchShellWord(marker) + "\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.worker, "execute", "--reason", "validate file approval", "--body-file", path)
	cmd.Stdin = strings.NewReader("printf stdin")
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	request := f.waitRequest()
	var payload workspace.ApprovalRequest
	if json.Unmarshal([]byte(request.Body), &payload) != nil || payload.Command != source || payload.Reason != "validate file approval" {
		t.Fatal(request.Body)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("ran before review", err)
	}
	const replacement = "printf replaced"
	if err := os.WriteFile(path, []byte(replacement), 0o600); err != nil {
		t.Fatal(err)
	}
	f.claimRequest(request)
	if result, err := f.decide(request, true); err != nil || !result.Success {
		t.Fatal(result, err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err, diagnostic.String())
	}
	result := decodeExecutionOutput(t, diagnostic.Bytes())
	if !result.Success || result.Executed == nil || !*result.Executed || out.Len() != 0 {
		t.Fatal(result, out.String())
	}
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "x" {
		t.Fatal("approved bytes did not run once", err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != replacement {
		t.Fatal("input file was modified by the command", err)
	}
}

func TestPublicLegacySendNotice(t *testing.T) {
	f := newPublicApprovalFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := f.child(ctx, f.worker, "send-heredoc", "--to", "peer")
	body := "legacy stdin body"
	cmd.Stdin = strings.NewReader(body)
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Run(); err != nil {
		t.Fatal(err, diagnostic.String())
	}
	var result protocolOutput
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || !result.Success {
		t.Fatal(result, err)
	}
	const notice = "send-heredoc is deprecated. Use panepals send --to <target> --body-file <absolute path>.\n"
	if strings.Count(diagnostic.String(), notice) != 1 {
		t.Fatal(diagnostic.String())
	}
	if stored := f.sent("worker", body); stored.To != "peer" {
		t.Fatal(stored)
	}
}
