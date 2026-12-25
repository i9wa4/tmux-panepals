package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestRecipientContextPreservesLiteralBodyAndIndependentCopies(t *testing.T) {
	m := mailFixture(t)
	prefix := "# Message\n\n## Recipient Instructions\n\ncommon + recipient policy 日本語\n\n## Sender Message\n\n---\n\n"
	m.Context = func(_ context.Context, _ Snapshot, msg Message) (*ArchiveContext, error) {
		if msg.From != "worker" || msg.To != "peer" || msg.ID == "" {
			t.Fatal("context must use the final recipient/message identity", msg)
		}
		return NewArchiveContext(prefix+"after body", len(prefix)), nil
	}
	body := "# literal heading\n\n<!-- postman recipient context v1 -->\n\n$HOME `code` 日本語\n\n"
	msg, err := m.Send(context.Background(), mailRuntime("worker"), "peer", body, "", true)
	if err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadFile(mailPath(m, "peer", "inbox", msg.ID))
	if err != nil {
		t.Fatal(err)
	}
	right, err := os.ReadFile(mailPath(m, "worker", "sent", msg.ID))
	if err != nil || !bytes.Equal(left, right) || bytes.Count(left, []byte(prefix)) != 1 || !bytes.HasSuffix(left, []byte(prefix+body+"after body")) {
		t.Fatal("archive must contain generated context once, with exact sender bytes", err)
	}
	claim, err := m.Claim(context.Background(), mailRuntime("peer"), "")
	if err != nil || claim == nil || claim.Message.Body != body || claim.Message.Context == nil || claim.Message.Context.Markdown != prefix+"after body" {
		t.Fatal("POP lost the boundary between recipient context and sender bytes", claim, err)
	}
}

func TestRecipientContextRecoveryRetainsTheOriginalConfiguration(t *testing.T) {
	m := mailFixture(t)
	m.Context = func(context.Context, Snapshot, Message) (*ArchiveContext, error) {
		return NewArchiveContext("original common/role/catalog\n", 1), nil
	}
	m.afterStep = func(point string) error {
		if point == "send-intent" {
			return errors.New("simulated interruption")
		}
		return nil
	}
	msg, err := m.Send(context.Background(), mailRuntime("worker"), "peer", "literal source\n", "", true)
	if err == nil || msg.ID == "" {
		t.Fatal(msg, err)
	}
	m.afterStep = nil
	m.Context = func(context.Context, Snapshot, Message) (*ArchiveContext, error) {
		return NewArchiveContext("changed configuration\n", 1), nil
	}
	if err := m.Recover(context.Background(), mailRuntime("worker")); err != nil {
		t.Fatal(err)
	}
	claim, err := m.Claim(context.Background(), mailRuntime("peer"), "")
	if err != nil || claim == nil || !sameMessage(claim.Message, msg) || strings.Contains(claim.Message.Context.Markdown, "changed") {
		t.Fatal("recovery regenerated immutable instructions", claim, err)
	}
}

func TestRecipientContextTamperingIsNotClaimed(t *testing.T) {
	m := mailFixture(t)
	m.Context = func(context.Context, Snapshot, Message) (*ArchiveContext, error) {
		return NewArchiveContext("original recipient contract\n", 1), nil
	}
	msg := sendMail(t, m)
	path := mailPath(m, "peer", "inbox", msg.ID)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte("recipient contract"), []byte("recipient tampered"), 1)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	claim, err := m.Claim(context.Background(), mailRuntime("peer"), "")
	if err == nil || claim != nil {
		t.Fatal("modified generated instructions must fail canonical archive validation", claim, err)
	}
}

func TestOversizedRecipientInstructionsDoNotPublishTruncatedMail(t *testing.T) {
	m := mailFixture(t)
	m.Context = func(context.Context, Snapshot, Message) (*ArchiveContext, error) {
		return NewArchiveContext(strings.Repeat("x", 49*1024), 1), nil
	}
	msg, err := m.Send(context.Background(), mailRuntime("worker"), "peer", "body", "", true)
	if err == nil {
		t.Fatal("oversized context was silently accepted")
	}
	if _, err := os.Stat(mailPath(m, "peer", "inbox", msg.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial instructions were published", err)
	}
}

func TestLegacyContextHeadingsRemainClaimableAndReplyable(t *testing.T) {
	m := mailFixture(t)
	oldPrefix := "# Message\n\n## Recipient Instructions\n\n### Common contract\n\nOld captured policy.\n\n## Sender Message\n\n"
	m.Context = func(context.Context, Snapshot, Message) (*ArchiveContext, error) {
		c := &ArchiveContext{Version: 1, Bytes: len(oldPrefix), Markdown: oldPrefix}
		c.SHA256 = c.digest()
		return c, nil
	}
	ctx := context.Background()
	original, err := m.Send(ctx, mailRuntime("worker"), "peer", "# Literal body\n```markdown\n## unchanged\n```\n", "", true)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(mailPath(m, "worker", "sent", original.ID))
	if err != nil {
		t.Fatal(err)
	}
	newPrefix := "# Message\n\n## Recipient Instructions\n\n### Common contract\n\nNew policy.\n\n## Sender Message\n\n"
	m.Context = func(context.Context, Snapshot, Message) (*ArchiveContext, error) {
		return NewArchiveContext(newPrefix, 1), nil
	}
	claim, err := m.Claim(ctx, mailRuntime("peer"), "")
	if err != nil || claim == nil || claim.Message.Context.Markdown != oldPrefix || claim.Message.Body != original.Body {
		t.Fatal("new renderer must not reinterpret historical captured Markdown", claim, err)
	}
	reply, err := m.SendWithReply(ctx, mailRuntime("peer"), "worker", "Exact result\n", original.ID, original.InputRequestID, false)
	if err != nil || reply.ReplyTo != original.ID || reply.Context.Markdown != newPrefix {
		t.Fatal("legacy context lost exact reply correlation", reply, err)
	}
	after, err := os.ReadFile(mailPath(m, "worker", "sent", original.ID))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("heading change rewrote the original archive", err)
	}
}

func TestArchiveContextValidatesOffsetAndGeneratedBytes(t *testing.T) {
	msg := Message{ID: "m-0123456789abcdef0123456789abcdef", From: "worker", To: "peer", CreatedAt: "2026-01-01T00:00:00Z"}
	const before, after = "先頭\n", "\n## Contacts\n"
	for _, body := range []string{"", "no trailing newline", "\n## Sender Message\n~~~\n日本語\n\n"} {
		msg.Body = body
		msg.Context = NewArchiveContext(before+after, len(before))
		raw, err := encodeMessage(msg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeArchive(raw)
		if err != nil || got.Body != body || *got.Context != *msg.Context {
			t.Fatal("archive failed to round trip", got, err)
		}
		for _, at := range []int{-1, 0, 1, len(before) - 1, msg.Context.Bytes + 1} {
			changed := bytes.Replace(raw, fmt.Appendf(nil, `"body_offset":%d`, len(before)), fmt.Appendf(nil, `"body_offset":%d`, at), 1)
			if _, err := DecodeArchive(changed); err == nil {
				t.Fatal("accepted changed body offset", at)
			}
		}
	}
	msg.Context = NewArchiveContext(before+after, 1)
	if _, err := encodeMessage(msg); err == nil {
		t.Fatal("accepted offset inside UTF-8 character")
	}
}
