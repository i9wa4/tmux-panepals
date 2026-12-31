package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeExternalReplyClosesExactCLIObligation(t *testing.T) {
	f := newPublicApprovalFixture(t)
	bodies, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	topology := fmt.Sprintf("---\nbody_file_dirs:\n  - %q\n---\n\n## `edges`\n```mermaid\ngraph LR\nworker --- peer\nworker --- owner\nclass worker interface_node\nclass owner external_node\n```\n\n## `worker`\nWorker\n\n## `peer`\nPeer\n", bodies)
	if err := os.WriteFile(f.config, []byte(topology), 0o600); err != nil {
		t.Fatal(err)
	}
	invoke := func(input string, args ...string) []byte {
		t.Helper()
		cmd := f.child(context.Background(), f.worker, args...)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture CLI %q: %v: %s", args, err, out)
		}
		return out
	}
	var mailbox struct{ Root string }
	if err := json.Unmarshal(invoke("{}", "external", "T1-C1234"), &mailbox); err != nil || mailbox.Root == "" {
		t.Fatalf("synthetic binding: %+v %v", mailbox, err)
	}
	const prompt = "verified local prompt\n"
	invoke(prompt, "external")
	claimed, err := f.run(f.worker, "", "pop")
	if err != nil || !claimed.Success || claimed.MarkdownPath == nil ||
		claimed.Self.InboundCount == nil || *claimed.Self.InboundCount != 1 {
		t.Fatalf("native claim before reply: %+v %v", claimed, err)
	}
	source := readProtocolArchive(t, *claimed.MarkdownPath)
	if source.Body != prompt || source.External == nil {
		t.Fatalf("native source: %+v", source)
	}
	const answer = "recipient-facing result\n"
	path := filepath.Join(bodies, "reply.md")
	if err := os.WriteFile(path, []byte(answer), 0o600); err != nil {
		t.Fatal(err)
	}
	response, err := f.run(f.worker, "", "send", "--to", source.ID, "--body-file", path)
	if err != nil || !response.Success || response.Self.InboundCount == nil || *response.Self.InboundCount != 0 {
		t.Fatalf("exact reply did not close native obligation: %+v %v", response, err)
	}
	reply := f.sent("worker", answer)
	if reply.External == nil || reply.External.SourceMessageID != source.ID ||
		len(reply.Replies) != 1 || reply.Replies[0].MessageID != source.ID ||
		reply.Replies[0].InputRequestID != source.InputRequestID {
		t.Fatalf("wrong native reply linkage: %+v", reply)
	}
	raw, err := os.ReadFile(filepath.Join(mailbox.Root, "outbox", reply.ID+".md"))
	if err != nil || string(raw) != answer {
		t.Fatalf("external projection changed exact reply: %q %v", raw, err)
	}
}
