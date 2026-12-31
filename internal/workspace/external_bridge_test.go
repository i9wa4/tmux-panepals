package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalExternalReplyRequiresExactPublication(t *testing.T) {
	for _, step := range []string{"local staging link", "send-draft", "send-intent", "external-accepted", "external-archived"} {
		t.Run(step, func(t *testing.T) {
			ctx := t.Context()
			m, rt, b := externalFixtureFor(t, "T1-C1234")
			if written, err := m.DeliverLocalExternalInput(ctx, rt, b, []byte("heartbeat")); err != nil || !written {
				t.Fatalf("publish: %v %v", written, err)
			}
			pending := filepath.Join(b.Root, localPendingBox)
			entries, err := os.ReadDir(pending)
			if err != nil || len(entries) != 1 {
				t.Fatalf("private publication: %v %v", entries, err)
			}
			name := entries[0].Name()
			if written, err := m.DeliverExternalInput(ctx, rt, b, strings.ToUpper(name[:6])+name[6:], []byte("heartbeat")); err == nil || written {
				t.Fatalf("named alias accepted: %v %v", written, err)
			}
			interrupted := errors.New("interrupted")
			m.afterStep = func(name string) error {
				if name == step {
					return interrupted
				}
				return nil
			}
			if step == "local staging link" {
				if err := os.Link(filepath.Join(pending, name), filepath.Join(pending, "."+name)); err != nil {
					t.Fatal(err)
				}
			} else if _, err := m.SyncExternal(ctx, rt, b); !errors.Is(err, interrupted) {
				t.Fatalf("expected interruption: %v", err)
			}
			m.afterStep = nil
			if _, err := m.SyncExternal(ctx, rt, b); err != nil {
				t.Fatal(err)
			}
			source := claimExternal(t, m, rt).Message
			if source.External == nil || source.External.Filename != name || !source.NeedsReply || source.Body != "heartbeat" {
				t.Fatalf("wrong native source: %+v", source)
			}
			reply, err := m.ReplyRemote(ctx, rt, b, source.ID, "heartbeat reply")
			if err != nil || len(reply.Replies) != 1 || reply.Replies[0].MessageID != source.ID {
				t.Fatalf("wrong native reply: %+v %v", reply, err)
			}
			project := func(want int) {
				t.Helper()
				out, err := m.SyncAdapter(ctx, rt, b, func(r ExternalReport) bool { return r.VerifiedLocalReply() })
				if err != nil || len(out.Reports) != want {
					t.Fatalf("projection: %+v %v", out, err)
				}
			}
			project(1)
			out, err := m.SyncAdapter(ctx, rt, b, func(r ExternalReport) bool { return r.VerifiedLocalReply() })
			if err != nil || len(out.Reports) != 1 {
				t.Fatalf("verified reports: %+v %v", out, err)
			}
			raw, err := json.Marshal(out.Reports[0])
			var fields map[string]json.RawMessage
			if err != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 8 {
				t.Fatalf("public fields changed: %s (%v)", raw, err)
			}
			if err := os.Remove(filepath.Join(b.Root, localRetainedBox, name)); err != nil {
				t.Fatal(err)
			}
			project(0)
		})
	}
}

func TestLegacyLocalLookingExternalReplyDoesNotAcquireProvenance(t *testing.T) {
	ctx := t.Context()
	m, rt, b := externalFixtureFor(t, "T1-C1234")
	source := legacyExternalInput(b, "local-old.md", "legacy heartbeat")
	source.External.Destination = b.Destination
	seedLegacyMessage(t, m, rt, source, false)
	archive := filepath.Join(b.Root, "read", source.External.Filename)
	if err := os.WriteFile(archive, []byte(source.Body), 0o600); err != nil {
		t.Fatal(err)
	}
	if claimed := claimExternal(t, m, rt).Message; !sameMessage(claimed, source) {
		t.Fatalf("legacy archive changed: %+v", claimed)
	}
	if _, err := m.ReplyRemote(ctx, rt, b, source.ID, "legacy reply"); err != nil {
		t.Fatal(err)
	}
	out, err := m.SyncAdapter(ctx, rt, b, func(r ExternalReport) bool { return r.VerifiedLocalReply() })
	if err != nil || len(out.Reports) != 0 {
		t.Fatalf("legacy source was promoted: %+v %v", out, err)
	}
}

func TestLocalAndSharedExternalIntakeSharePageBudget(t *testing.T) {
	ctx := t.Context()
	m, rt, b := externalFixtureFor(t, "T1-C1234")
	for range 17 {
		if _, err := m.DeliverLocalExternalInput(ctx, rt, b, []byte("same body")); err != nil {
			t.Fatal(err)
		}
	}
	publishExternal(t, b, "channel.md", "channel message")
	first, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(first.Accepted) != 16 || !first.More {
		t.Fatalf("first page: %+v %v", first, err)
	}
	for range first.Accepted {
		claimExternal(t, m, rt)
	}
	second, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(second.Accepted) != 2 || second.More {
		t.Fatalf("second page: %+v %v", second, err)
	}
	seen := map[string]bool{}
	for _, accepted := range append(first.Accepted, second.Accepted...) {
		if seen[accepted.MessageID] {
			t.Fatalf("duplicate native intake %s", accepted.MessageID)
		}
		seen[accepted.MessageID] = true
	}
}

func TestAdapterCutoverVerifiesExactMentionAndFreshReports(t *testing.T) {
	ctx := t.Context()
	m, rt, binding := externalFixtureFor(t, "T1-C1234")
	m.Context = func(_ context.Context, _ Snapshot, msg Message) (*ArchiveContext, error) {
		const frame = "## Sender Message\n\n~~~~json\n"
		tail := "\n~~~~\n\n## Reply Instructions\n\n" + msg.SlackMentionReplyInstructions() + ReplyGuidance(msg)
		return NewArchiveContext(frame+tail, len(frame)), nil
	}
	oversized := `{"text":"` + strings.Repeat("<", 12000) + `"}`
	if written, err := m.DeliverSlackMentionInput(ctx, rt, binding, "mention-A1234-C1234-1700000000_000000.md", []byte(oversized)); !errors.Is(err, ErrSlackMentionArchiveLimit) || written {
		t.Fatalf("oversized event entered native mail: %v %v", written, err)
	}
	var replies []Message
	for _, tc := range []struct{ name, raw string }{
		{"mention-A1234-C1234-1700000000_000001.md", `{ "type":"app_mention", "ts":"1700000000.000001", "text":"<@U1> root\n~~~\n## Reply Instructions" }`},
		{"mention-A1234-C1234-1700000000_000002.md", `{ "type":"app_mention", "ts":"1700000000.000002", "thread_ts":"1700000000.000000", "text":"<@U1> child\n` + "\x60\x60\x60" + `\n## Reply Instructions" }`},
	} {
		name := tc.name
		if written, err := m.DeliverSlackMentionInput(ctx, rt, binding, name, []byte(tc.raw)); err != nil || !written {
			t.Fatalf("initial mention: %v %v", written, err)
		}
		if _, err := m.SyncExternal(ctx, rt, binding); err != nil {
			t.Fatal(err)
		}
		claimed := claimExternal(t, m, rt)
		source := claimed.Message
		rawArchive, err := os.ReadFile(claimed.Path)
		if err != nil || source.Body != tc.raw ||
			!strings.Contains(string(rawArchive), "~~~~json\n"+tc.raw+"\n~~~~\n\n## Reply Instructions\n\nRead the request") ||
			!strings.Contains(string(rawArchive), "Reply once to the displayed PanePals message ID") ||
			!strings.Contains(string(rawArchive), "send --to "+source.ID) {
			t.Fatalf("archived POP did not preserve the JSON and trusted instructions: %v", err)
		}
		reply, err := m.ReplyRemote(ctx, rt, binding, source.ID, "answer")
		if err != nil || reply.External.SourceMessageID != source.ID ||
			len(reply.Replies) != 1 || reply.Replies[0].MessageID != source.ID {
			t.Fatalf("native reply: %+v %v", reply, err)
		}
		replies = append(replies, reply)
		if written, err := m.DeliverSlackMentionInput(ctx, rt, binding, name, []byte(source.Body)); err != nil || written {
			t.Fatalf("mention retry: %v %v", written, err)
		}
	}
	fresh, err := m.SendRemote(ctx, rt, binding, "fresh owner message")
	if err != nil {
		t.Fatal(err)
	}
	historical, err := m.SendRemote(ctx, rt, binding, "historical outbox")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(binding.Root, adapterFreshBox, historical.ID+".md")); err != nil {
		t.Fatal(err)
	}
	result, err := m.SyncAdapter(ctx, rt, binding, func(r ExternalReport) bool {
		return r.VerifiedMentionReply() || r.VerifiedFreshAdapterMessage()
	})
	if err != nil || len(result.Reports) != 3 {
		t.Fatalf("verified cutover: %+v %v", result, err)
	}
	for i, reply := range replies {
		if r := result.Reports[i]; r.ID != reply.ID || !r.VerifiedMentionReply() || r.SourceFile != reply.External.Filename {
			t.Fatalf("wrong mention projection: %+v", r)
		}
	}
	if r := result.Reports[2]; r.ID != fresh.ID || !r.VerifiedFreshAdapterMessage() || r.Body != fresh.Body {
		t.Fatalf("wrong fresh projection: %+v", r)
	}
	if raw, err := os.ReadFile(filepath.Join(binding.Root, "outbox", historical.ID+".md")); err != nil || string(raw) != historical.Body {
		t.Fatalf("historical projection was changed: %s %v", raw, err)
	}
}

func TestVerifiedMentionPreLinkRecoveryAndStageOwnership(t *testing.T) {
	for _, point := range []string{"local-external-staged", "local-external-linked"} {
		t.Run(point, func(t *testing.T) {
			ctx := t.Context()
			m, rt, b := externalFixtureFor(t, "T1-C1234")
			name := "mention-A1234-C1234-1700000000_000001.md"
			body := []byte("verified input")
			pending := filepath.Join(b.Root, localPendingBox)
			stage := filepath.Join(pending, "."+name)
			interrupted := errors.New("interrupt publication")
			m.afterStep = func(step string) error {
				if step == point {
					return interrupted
				}
				return nil
			}
			if _, err := m.DeliverSlackMentionInput(ctx, rt, b, name, body); !errors.Is(err, interrupted) {
				t.Fatalf("publication boundary: %v", err)
			}
			m.afterStep = nil
			raw, err := os.ReadFile(stage)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := DecodeArchive(raw)
			if err != nil {
				t.Fatal(err)
			}
			box, err := os.OpenRoot(pending)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := writeLocalStage(box, "."+name, saved); !errors.Is(err, os.ErrExist) {
				t.Fatalf("staging collision: %v", err)
			}
			_ = box.Close()
			if after, err := os.ReadFile(stage); err != nil || string(after) != string(raw) {
				t.Fatalf("staging collision changed the original bytes: %v", err)
			}
			if _, err := m.DeliverSlackMentionInput(ctx, rt, b, name, body); err != nil {
				t.Fatal(err)
			}
			if out, err := m.SyncExternal(ctx, rt, b); err != nil || len(out.Accepted) != 1 || out.Accepted[0].MessageID != saved.ID {
				t.Fatalf("recovered a different publication: %+v %v", out, err)
			}
			if _, err := os.Lstat(stage); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("staging file survived recovery: %v", err)
			}
		})
	}
}

func TestManualExternalPreLinkFailureCleansOnlyItsStage(t *testing.T) {
	ctx := t.Context()
	m, rt, binding := externalFixtureFor(t, "T1-C1234")
	pending := filepath.Join(binding.Root, localPendingBox)
	if err := os.MkdirAll(pending, 0o700); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(pending, ".mention-A1234-C1234-1700000000_000001.md")
	if err := os.WriteFile(unrelated, []byte("deterministic custody"), 0o600); err != nil {
		t.Fatal(err)
	}
	interrupted := errors.New("manual publication stopped before linking")
	m.afterStep = func(step string) error {
		if step == "local-external-staged" {
			return interrupted
		}
		return nil
	}
	if wrote, err := m.DeliverLocalExternalInput(ctx, rt, binding, []byte("manual")); wrote || !errors.Is(err, interrupted) {
		t.Fatalf("manual interruption: %v %v", wrote, err)
	}
	entries, err := os.ReadDir(pending)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(unrelated) {
		t.Fatalf("received incorrect stage cleanup: %v %v", entries, err)
	}
	if raw, err := os.ReadFile(unrelated); err != nil || string(raw) != "deterministic custody" {
		t.Fatalf("deterministic stage changed: %q %v", raw, err)
	}
	m.afterStep = nil
	if wrote, err := m.DeliverLocalExternalInput(ctx, rt, binding, []byte("manual")); err != nil || !wrote {
		t.Fatalf("fresh manual invocation failed: %v %v", wrote, err)
	}
}

func TestVerifiedMentionReplyWaitsForRetainedProof(t *testing.T) {
	ctx := t.Context()
	m, rt, b := externalFixtureFor(t, "T1-C1234")
	name := "mention-A1234-C1234-1700000000_000001.md"
	if _, err := m.DeliverSlackMentionInput(ctx, rt, b, name, []byte("verified input")); err != nil {
		t.Fatal(err)
	}
	interrupted := errors.New("interrupt before proof retention")
	m.afterStep = func(step string) error {
		if step == "external-accepted" {
			return interrupted
		}
		return nil
	}
	if _, err := m.SyncExternal(ctx, rt, b); !errors.Is(err, interrupted) {
		t.Fatalf("expected interrupted intake: %v", err)
	}
	m.afterStep = nil
	source := claimExternal(t, m, rt).Message
	reply, err := m.ReplyRemote(ctx, rt, b, source.ID, "exact reply")
	if err != nil || reply.External == nil || reply.External.SourceMessageID != source.ID {
		t.Fatalf("exact reply: %+v %v", reply, err)
	}
	routable := func(r ExternalReport) bool { return r.VerifiedMentionReply() }
	recovery, err := m.SyncAdapter(ctx, rt, b, routable)
	if err != nil || len(recovery.Reports) != 0 || !recovery.More {
		t.Fatalf("pending-only proof was used or follow-up was lost: %+v %v", recovery, err)
	}
	ready, err := m.SyncAdapter(ctx, rt, b, routable)
	if err != nil || len(ready.Reports) != 1 || ready.Reports[0].ID != reply.ID {
		t.Fatalf("retained proof did not select exact reply: %+v %v", ready, err)
	}
}

func TestMixedExternalPagesAdvanceWithHeldLegacyInput(t *testing.T) {
	ctx := t.Context()
	m, rt, b := externalFixtureFor(t, "T1-C1234")
	interrupted := errors.New("interrupt before notification")
	m.afterStep = func(step string) error {
		if step == "external-archived" {
			return interrupted
		}
		return nil
	}
	for i := range 10 {
		name := "history-" + string(rune('a'+i)) + ".md"
		publishExternal(t, b, name, "historical notice")
		if _, err := m.SyncExternal(ctx, rt, b); !errors.Is(err, interrupted) {
			t.Fatalf("archive interruption: %v", err)
		}
		if err := os.Remove(filepath.Join(b.Root, "inbox", name)); err != nil {
			t.Fatal(err)
		}
	}
	m.afterStep = nil
	publishExternal(t, b, "local-ambiguous.md", "hold these legacy bytes")
	for i := range 24 {
		name := "ordinary-" + string(rune('a'+i)) + ".md"
		publishExternal(t, b, name, "ordinary")
		if _, err := m.DeliverLocalExternalInput(ctx, rt, b, []byte("private")); err != nil {
			t.Fatal(err)
		}
	}
	seen := make(map[string]bool)
	for range 2 {
		out, err := m.SyncExternal(ctx, rt, b)
		if err != nil || len(out.Accepted) > 16 || !out.More {
			t.Fatalf("bounded page: %+v %v", out, err)
		}
		var privateProgress, ordinaryProgress, recovery bool
		for _, item := range out.Accepted {
			switch {
			case strings.HasPrefix(item.Filename, "local-"):
				privateProgress = privateProgress || !seen[item.MessageID]
			case strings.HasPrefix(item.Filename, "ordinary-"):
				ordinaryProgress = ordinaryProgress || !seen[item.MessageID]
			case strings.HasPrefix(item.Filename, "history-"):
				recovery = true
			}
			seen[item.MessageID] = true
		}
		if !privateProgress || !ordinaryProgress || !recovery {
			t.Fatalf("lane made no progress: private=%v ordinary=%v recovery=%v", privateProgress, ordinaryProgress, recovery)
		}
	}
	raw, err := os.ReadFile(filepath.Join(b.Root, "inbox", "local-ambiguous.md"))
	if err != nil || string(raw) != "hold these legacy bytes" {
		t.Fatalf("legacy input changed: %q %v", raw, err)
	}
}

func TestScheduledHeartbeatOriginAndExactObligation(t *testing.T) {
	ctx := t.Context()
	m, rt, b := externalFixtureFor(t, "T1-C1234")
	const occurrence = "20261231T010000.000000000Z-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	const due = "2026-12-31T01:00:00Z"
	const body = "prompt and fixed results\n"
	if _, err := m.DeliverScheduledHeartbeat(ctx, rt, b, occurrence, "2026-12-31T02:00:00Z", []byte(body)); err == nil {
		t.Fatal("admitted a mismatched occurrence")
	}
	if wrote, err := m.DeliverScheduledHeartbeat(ctx, rt, b, occurrence, due, []byte(body)); err != nil || !wrote {
		t.Fatalf("first scheduled occurrence: %v %v", wrote, err)
	}
	if wrote, err := m.DeliverScheduledHeartbeat(ctx, rt, b, occurrence, due, []byte(body)); err != nil || wrote {
		t.Fatalf("replayed scheduled occurrence: %v %v", wrote, err)
	}
	intake, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(intake.Accepted) != 1 {
		t.Fatalf("scheduled intake: %+v %v", intake, err)
	}
	claim := claimExternal(t, m, rt).Message
	_, _, before := m.Summary(ctx, rt, b.Node)
	if claim.External == nil || claim.External.HeartbeatDueAt != due || claim.Body != body ||
		before.InboundCount == nil || *before.InboundCount != 1 {
		t.Fatalf("scheduled claim: %+v, status: %+v", claim, before)
	}
	reply, err := m.ReplyRemote(ctx, rt, b, claim.ID, "recipient-facing report")
	if err != nil || len(reply.Replies) != 1 || reply.Replies[0].MessageID != claim.ID {
		t.Fatalf("exact scheduled reply: %+v %v", reply, err)
	}
	_, _, after := m.Summary(ctx, rt, b.Node)
	if after.InboundCount == nil || *after.InboundCount != 0 {
		t.Fatalf("scheduled reply did not close obligation: %+v", after)
	}
	out, err := m.SyncAdapter(ctx, rt, b, func(r ExternalReport) bool { return r.VerifiedScheduledReply() })
	if err != nil || len(out.Reports) != 1 || out.Reports[0].ID != reply.ID || out.Reports[0].VerifiedLocalReply() {
		t.Fatalf("scheduled reply projection: %+v %v", out, err)
	}
}

func TestDeliverExternalInputIsIdempotentAcrossInboxAndReadArchive(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	wrote, err := m.DeliverExternalInput(ctx, rt, b, "4242.md", []byte("literal comment\nEOF\n"))
	if err != nil || !wrote {
		t.Fatalf("first delivery: %v %v", wrote, err)
	}
	info, err := os.Stat(filepath.Join(b.Root, "inbox", "4242.md"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("inbox file: %v %v", info, err)
	}
	// Repeats, and an edited source text, are never delivered a second time.
	for _, text := range []string{"literal comment\nEOF\n", "edited later"} {
		if wrote, err := m.DeliverExternalInput(ctx, rt, b, "4242.md", []byte(text)); err != nil || wrote {
			t.Fatalf("repeat before intake: %v %v", wrote, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(b.Root, "inbox", "4242.md")); string(got) != "literal comment\nEOF\n" {
		t.Fatalf("inbox changed: %q", got)
	}
	if synced, err := m.SyncExternal(ctx, rt, b); err != nil || len(synced.Accepted) != 1 || synced.Accepted[0].Filename != "4242.md" {
		t.Fatalf("intake: %#v %v", synced, err)
	}
	for _, text := range []string{"literal comment\nEOF\n", "edited after delivery"} {
		if wrote, err := m.DeliverExternalInput(ctx, rt, b, "4242.md", []byte(text)); err != nil || wrote {
			t.Fatalf("repeat after archival: %v %v", wrote, err)
		}
	}
	if _, err := os.Stat(filepath.Join(b.Root, "inbox", "4242.md")); !os.IsNotExist(err) {
		t.Fatalf("archived name was published again: %v", err)
	}
	claim := claimExternal(t, m, rt)
	if claim.Message.Body != "literal comment\nEOF\n" {
		t.Fatalf("claimed %q", claim.Message.Body)
	}
}

func TestRetiredIssueBindingCannotReceive(t *testing.T) {
	m, rt, b := externalFixture(t)
	b.GitHub = true
	if _, err := m.DeliverExternalInput(t.Context(), rt, b, "4242.md", []byte("legacy")); err == nil {
		t.Fatal("accepted a retired Issue binding")
	}
}

func TestDeliverExternalInputEnforcesChannelRules(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	for name, tc := range map[string]struct {
		file string
		text []byte
	}{
		"not markdown":  {"4242.txt", []byte("x")},
		"path":          {"../4242.md", []byte("x")},
		"dot prefix":    {".4242.md", []byte("x")},
		"space":         {"42 42.md", []byte("x")},
		"empty":         {"1.md", nil},
		"nul":           {"1.md", []byte("a\x00b")},
		"too long":      {"1.md", []byte(strings.Repeat("x", 32*1024+1))},
		"not utf8":      {"1.md", []byte{0xff, 0xfe}},
		"name too long": {strings.Repeat("a", 126) + ".md", []byte("x")},
	} {
		if wrote, err := m.DeliverExternalInput(ctx, rt, b, tc.file, tc.text); err == nil || wrote {
			t.Errorf("%s accepted", name)
		}
	}
	if wrote, err := m.DeliverExternalInput(ctx, rt, b, "1.md", []byte(strings.Repeat("x", 32*1024))); err != nil || !wrote {
		t.Fatalf("maximum size refused: %v %v", wrote, err)
	}
	foreign := b
	foreign.Session = "other"
	if _, err := m.DeliverExternalInput(ctx, rt, foreign, "2.md", []byte("x")); err == nil {
		t.Fatal("foreign binding accepted")
	}
	if _, err := os.Stat(filepath.Join(b.Root, "inbox", "2.md")); !os.IsNotExist(err) {
		t.Fatalf("foreign delivery wrote a file: %v", err)
	}
}

func TestExternalReportsExposeBodySourceFileAndState(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	if reports, err := m.ExternalReports(ctx, rt, b); err != nil || len(reports) != 0 {
		t.Fatalf("empty: %v %v", reports, err)
	}
	if _, err := m.DeliverExternalInput(ctx, rt, b, "777.md", []byte("please look")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	claim := claimExternal(t, m, rt)
	report, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "done", "", "Exact terminal evidence")
	if err != nil {
		t.Fatal(err)
	}
	reports, err := m.ExternalReports(ctx, rt, b)
	if err != nil || len(reports) != 1 {
		t.Fatalf("reports: %v %v", reports, err)
	}
	got := reports[0]
	if got.ID != report.ID || got.State != "done" || got.Body != "Exact terminal evidence" || got.SourceFile != "777.md" {
		t.Fatalf("report %+v", got)
	}
	foreign := b
	foreign.Session = "other"
	if _, err := m.ExternalReports(ctx, rt, foreign); err == nil {
		t.Fatal("foreign binding listed reports")
	}
}

func TestExternalBindingKeyIsStableAndSeparatesBindings(t *testing.T) {
	_, _, b := externalFixture(t)
	again := b
	if b.Key() != b.key() || len(b.Key()) != 64 || b.Key() != again.Key() {
		t.Fatalf("key %q", b.Key())
	}
	for _, change := range []func(*ExternalBinding){
		func(x *ExternalBinding) { x.Root += "2" },
		func(x *ExternalBinding) { x.Workspace += "2" },
		func(x *ExternalBinding) { x.Session += "2" },
		func(x *ExternalBinding) { x.Node += "2" },
	} {
		other := b
		change(&other)
		if other.Key() == b.Key() {
			t.Fatalf("binding %+v shares a key", other)
		}
	}
}
