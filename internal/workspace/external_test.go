package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type externalTestRuntime struct{ *storedRuntime }

func (externalTestRuntime) Name() string { return "team" }
func externalFixture(t *testing.T) (Mail, externalTestRuntime, ExternalBinding) {
	t.Helper()
	return externalFixtureFor(t, "")
}

func externalFixtureFor(t *testing.T, destination string) (Mail, externalTestRuntime, ExternalBinding) {
	t.Helper()
	m := mailFixture(t)
	rt := externalTestRuntime{storageRuntime()}
	tempRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := ExternalBinding{Root: filepath.Join(tempRoot, "external"), Workspace: "~/repo", Session: "team", Node: "worker", Destination: destination}
	if _, err := m.SyncExternal(context.Background(), rt, b); err != nil {
		t.Fatal(err)
	}
	return m, rt, b
}

func TestExternalFixtureCanonicalizesAliasedTempRoot(t *testing.T) {
	tempRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	realTemp := filepath.Join(tempRoot, "real")
	aliasTemp := filepath.Join(tempRoot, "alias")
	if err := os.Mkdir(realTemp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realTemp, aliasTemp); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", aliasTemp)
	_, _, binding := externalFixture(t)
	canonical, err := filepath.EvalSymlinks(binding.Root)
	if err != nil || binding.Root != canonical {
		t.Fatalf("fixture root retains temp alias: %q, %v", binding.Root, err)
	}
}

func TestExternalFreshInputPassesFullPageOfAttemptedReadArchives(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	markAttempted := func(id string) {
		t.Helper()
		err := m.Store.WithVerified(ctx, rt, func(ws *os.Root, snapshot Snapshot) error {
			runtime, err := privateDir(ws, "runtime", false)
			if err != nil {
				return err
			}
			defer func() { _ = runtime.Close() }()
			notices, err := privateDir(runtime, "notices", true)
			if err != nil {
				return err
			}
			defer func() { _ = notices.Close() }()
			return replaceJSON(notices, id+".json", noticeRecord{Version: 1, MessageID: id, Recipient: snapshot.Caller, Status: "unknown"})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 17; i++ {
		publishExternal(t, b, fmt.Sprintf("old-%02d.md", i), "old")
		result, err := m.SyncExternal(ctx, rt, b)
		if err != nil || len(result.Accepted) != 1 {
			t.Fatalf("old %d: %+v %v", i, result, err)
		}
		markAttempted(result.Accepted[0].MessageID)
	}
	publishExternal(t, b, "target.md", "new exact request")
	result, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(result.Accepted) != 1 || result.Accepted[0].Filename != "target.md" || result.More {
		t.Fatalf("fresh request stranded behind attempted archives: %+v %v", result, err)
	}
	markAttempted(result.Accepted[0].MessageID)
	retry, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(retry.Accepted) != 0 || retry.More {
		t.Fatalf("already attempted request replayed or false More: %+v %v", retry, err)
	}
}

func TestExternalOmittedFreshAfterDuplicatesPrecedesActionableRead(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	for i := 0; i < 17; i++ {
		name := fmt.Sprintf("aaa-%02d.md", i)
		publishExternal(t, b, name, "duplicate")
		result, err := m.SyncExternal(ctx, rt, b)
		if err != nil || len(result.Accepted) != 1 {
			t.Fatalf("seed %d: accepted=%d err=%v", i, len(result.Accepted), err)
		}
		err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, snapshot Snapshot) error {
			runtime, err := privateDir(ws, "runtime", false)
			if err != nil {
				return err
			}
			defer func() { _ = runtime.Close() }()
			notices, err := privateDir(runtime, "notices", true)
			if err != nil {
				return err
			}
			defer func() { _ = notices.Close() }()
			return replaceJSON(notices, result.Accepted[0].MessageID+".json", noticeRecord{Version: 1, MessageID: result.Accepted[0].MessageID, Recipient: snapshot.Caller, Status: "unknown"})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Keep one separate historical READ archive actionable. The duplicate
	// fresh filenames all have durable notification reservations.
	publishExternal(t, b, "zzz-old.md", "old")
	old, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(old.Accepted) != 1 || old.Accepted[0].Filename != "zzz-old.md" {
		t.Fatalf("seed old READ: accepted=%+v err=%v", old.Accepted, err)
	}
	for i := 0; i < 17; i++ {
		publishExternal(t, b, fmt.Sprintf("aaa-%02d.md", i), "duplicate")
	}
	publishExternal(t, b, "aaa-17.md", "fresh")
	page, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(page.Accepted) != 0 || !page.More {
		t.Fatalf("omitted fresh must defer actionable READ: accepted=%d more=%t err=%v", len(page.Accepted), page.More, err)
	}
	next, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(next.Accepted) != 2 || next.Accepted[0].Filename != "aaa-17.md" || next.Accepted[1].Filename != "zzz-old.md" || next.More {
		t.Fatalf("continuation must handle fresh before READ: accepted=%+v more=%t err=%v", next.Accepted, next.More, err)
	}
}

func TestChannelInputNamesBeyond4096AndMalformedTail(t *testing.T) {
	dir := t.TempDir()
	for i := 4096; i >= 0; i-- {
		name := fmt.Sprintf("request-%05d.md", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("request"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	names, omitted, err := channelInputNames(context.Background(), root, nil)
	if err != nil || !omitted || len(names) != 17 || names[0] != "request-00000.md" || names[len(names)-1] != "request-00016.md" {
		t.Fatalf("large channel scan: %d names, %v", len(names), err)
	}
	late, lateOmitted, err := channelInputNames(context.Background(), root, func(name string) (bool, error) {
		return name >= "request-04080.md", nil
	})
	if err != nil || lateOmitted || len(late) != 17 || late[0] != "request-04080.md" || late[16] != "request-04096.md" {
		t.Fatalf("late actionable names: %d names, %v", len(late), err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad name.md"), []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if names, _, err := channelInputNames(context.Background(), root, nil); err == nil || names != nil {
		t.Fatalf("malformed tail was accepted: %d names, %v", len(names), err)
	}
}

func TestExternalLargeChannelReadAndInboxContinuation(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	publishExternal(t, b, "old-00000.md", "old")
	first, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(first.Accepted) != 1 {
		t.Fatalf("seed archive: %+v %v", first, err)
	}
	seed := first.Accepted[0].message
	err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, snapshot Snapshot) error {
		runtime, err := privateDir(ws, "runtime", false)
		if err != nil {
			return err
		}
		defer func() { _ = runtime.Close() }()
		notices, err := privateDir(runtime, "notices", true)
		if err != nil {
			return err
		}
		defer func() { _ = notices.Close() }()
		for i := 0; i < 4097; i++ {
			msg := seed
			if i != 0 {
				external := *seed.External
				msg.External = &external
				msg.ID = fmt.Sprintf("m-%032x", 100000+i)
				msg.InputRequestID = fmt.Sprintf("ireq_%032x", 100000+i)
				msg.External.Filename = fmt.Sprintf("old-%05d.md", i)
				msg.External.ExchangeID = msg.ID
				raw, err := encodeMessage(msg)
				if err != nil {
					return err
				}
				if err := os.WriteFile(mailPath(m, externalRole(b.key()), "sent", msg.ID), raw, 0o600); err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(b.Root, "read", msg.External.Filename), []byte("old"), 0o600); err != nil {
					return err
				}
			}
			if err := replaceJSON(notices, msg.ID+".json", noticeRecord{Version: 1, MessageID: msg.ID, Recipient: snapshot.Caller, Status: "unknown"}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	quietStart := time.Now()
	quiet, err := m.SyncExternal(ctx, rt, b)
	t.Logf("4097 attempted read archives quiet pass elapsed=%s; selected names bounded at 17", time.Since(quietStart))
	if err != nil || len(quiet.Accepted) != 0 || quiet.More {
		t.Fatalf("quiet attempted archive pass: accepted=%d more=%t err=%v", len(quiet.Accepted), quiet.More, err)
	}
	for i := 0; i < 17; i++ {
		publishExternal(t, b, fmt.Sprintf("new-%05d.md", i), "new")
	}
	page, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(page.Accepted) != 16 || !page.More {
		t.Fatalf("first actionable page: %+v %v", page, err)
	}
	for i, item := range page.Accepted {
		if item.Filename != fmt.Sprintf("new-%05d.md", i) {
			t.Fatalf("wrong first page order: %s at %d", item.Filename, i)
		}
	}
	err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, snapshot Snapshot) error {
		runtime, err := privateDir(ws, "runtime", false)
		if err != nil {
			return err
		}
		defer func() { _ = runtime.Close() }()
		notices, err := privateDir(runtime, "notices", true)
		if err != nil {
			return err
		}
		defer func() { _ = notices.Close() }()
		for _, item := range page.Accepted {
			if err := replaceJSON(notices, item.MessageID+".json", noticeRecord{Version: 1, MessageID: item.MessageID, Recipient: snapshot.Caller, Status: "unknown"}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	next, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(next.Accepted) != 1 || next.Accepted[0].Filename != "new-00016.md" || next.More {
		t.Fatalf("continuation beyond attempted archives: accepted=%d more=%t err=%v", len(next.Accepted), next.More, err)
	}
	err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, snapshot Snapshot) error {
		runtime, err := privateDir(ws, "runtime", false)
		if err != nil {
			return err
		}
		defer func() { _ = runtime.Close() }()
		notices, err := privateDir(runtime, "notices", true)
		if err != nil {
			return err
		}
		defer func() { _ = notices.Close() }()
		if err := replaceJSON(notices, next.Accepted[0].MessageID+".json", noticeRecord{Version: 1, MessageID: next.Accepted[0].MessageID, Recipient: snapshot.Caller, Status: "unknown"}); err != nil {
			return err
		}
		for i := 0; i < 17; i++ {
			id := seed.ID
			if i != 0 {
				id = fmt.Sprintf("m-%032x", 100000+i)
			}
			if err := notices.Remove(id + ".json"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	archivedPage, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(archivedPage.Accepted) != 16 || !archivedPage.More {
		t.Fatalf("archived read page: accepted=%d more=%t err=%v", len(archivedPage.Accepted), archivedPage.More, err)
	}
	for i, item := range archivedPage.Accepted {
		if item.Filename != fmt.Sprintf("old-%05d.md", i) {
			t.Fatalf("wrong archived page order: %s at %d", item.Filename, i)
		}
	}
	err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, snapshot Snapshot) error {
		runtime, err := privateDir(ws, "runtime", false)
		if err != nil {
			return err
		}
		defer func() { _ = runtime.Close() }()
		notices, err := privateDir(runtime, "notices", true)
		if err != nil {
			return err
		}
		defer func() { _ = notices.Close() }()
		for _, item := range archivedPage.Accepted {
			if err := replaceJSON(notices, item.MessageID+".json", noticeRecord{Version: 1, MessageID: item.MessageID, Recipient: snapshot.Caller, Status: "unknown"}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	last, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(last.Accepted) != 1 || last.Accepted[0].Filename != "old-00016.md" || last.More {
		t.Fatalf("archived read continuation: accepted=%d more=%t err=%v", len(last.Accepted), last.More, err)
	}
}

func TestExternalTerminalReportWithLargeUnrelatedInterfaceMail(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	publishExternal(t, b, "request.md", "exact request")
	first, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(first.Accepted) != 1 {
		t.Fatalf("intake: %+v %v", first, err)
	}
	claim := claimExternal(t, m, rt)
	sample := claim.Message
	sample.External = nil
	sample.Body = "unrelated"
	for i := 0; i < 4098; i++ {
		msg := sample
		msg.ID = fmt.Sprintf("m-%032x", 200000+i)
		msg.InputRequestID = fmt.Sprintf("ireq_%032x", 200000+i)
		raw, err := encodeMessage(msg)
		if err != nil {
			t.Fatal(err)
		}
		box := "inbox"
		if i%2 == 0 {
			box = "read"
		}
		if err := os.WriteFile(mailPath(m, b.Node, box, msg.ID), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "done", "", "exact terminal answer")
	if err != nil || report.External == nil || report.External.State != "done" {
		t.Fatalf("terminal report through unrelated mail: %+v %v", report, err)
	}
}

func publishExternal(t *testing.T, b ExternalBinding, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(b.Root, "inbox", name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func claimExternal(t *testing.T, m Mail, rt ExternalRuntime) *Claimed {
	t.Helper()
	c, err := m.Claim(context.Background(), rt, "")
	if err != nil || c == nil {
		t.Fatalf("claim: %v %#v", err, c)
	}
	return c
}

func TestExternalDurableRoundTripRestartAndPublicationGap(t *testing.T) {
	for _, state := range []string{"done", "blocked"} {
		t.Run(state, func(t *testing.T) {
			ctx := context.Background()
			m, rt, b := externalFixture(t)
			publishExternal(t, b, "request-1.md", "literal request\nEOF\n")
			first, err := m.SyncExternal(ctx, rt, b)
			if err != nil || len(first.Accepted) != 1 {
				t.Fatalf("intake: %#v %v", first, err)
			}
			claim := claimExternal(t, m, rt)
			if claim.Message.External == nil || claim.Message.Body != "literal request\nEOF\n" {
				t.Fatal("lost original text/provenance")
			}
			if _, err := os.Stat(filepath.Join(b.Root, "read", "request-1.md")); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(b.Root, "inbox", "request-1.md")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("not archived")
			}
			m.afterStep = func(step string) error {
				if step == "external-report-committed" {
					return errors.New("crash before outbox")
				}
				return nil
			}
			report, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, state, "", "Exact terminal evidence")
			if err == nil || report.ID == "" {
				t.Fatal("fault not exercised")
			}
			m2 := Mail{Store: m.Store}
			recovered, err := m2.SyncExternal(ctx, rt, b)
			if err != nil || len(recovered.Published) != 1 {
				t.Fatalf("recovery: %#v %v", recovered, err)
			}
			raw, err := os.ReadFile(filepath.Join(b.Root, "outbox", report.ID+".md"))
			if err != nil || !strings.Contains(string(raw), "Exact terminal evidence") {
				t.Fatal(err, string(raw))
			}
			same, err := m2.ReportExternal(ctx, rt, b, claim.Message.ID, state, "", "Exact terminal evidence")
			if err != nil || same.ID != report.ID {
				t.Fatal("rerun not idempotent", err)
			}
			if _, err := m2.ReportExternal(ctx, rt, b, claim.Message.ID, state, "", "changed result"); err == nil {
				t.Fatal("terminal overwrite accepted")
			}
			publishExternal(t, b, "request-1.md", "literal request\nEOF\n")
			if _, err := m2.SyncExternal(ctx, rt, b); err != nil {
				t.Fatal(err)
			}
			if next, err := m2.Claim(ctx, rt, ""); err != nil || next != nil {
				t.Fatal("duplicate action", err)
			}
			publishExternal(t, b, "Request-1.md", "literal request\nEOF\n")
			if _, err := m2.SyncExternal(ctx, rt, b); err == nil {
				t.Fatal("case-alias filename was accepted as a second identity")
			}
			if err := os.Remove(filepath.Join(b.Root, "inbox", "Request-1.md")); err != nil {
				t.Fatal(err)
			}
			publishExternal(t, b, "request-1.md", "changed request")
			if _, err := m2.SyncExternal(ctx, rt, b); err == nil {
				t.Fatal("changed-payload retry accepted")
			}
		})
	}
}

func TestPendingReportCandidateAndCommittedPublicationGap(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	publishExternal(t, b, "request.md", "exact request")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	claim := claimExternal(t, m, rt)
	candidate, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "pending", "invalid", "invalid scope")
	if err == nil || candidate.ID == "" {
		t.Fatal("prevalidation did not return a candidate ID and error", candidate, err)
	}
	if committed, err := m.ExternalReportCommitted(ctx, rt, b, candidate); err != nil || committed {
		t.Fatal("prevalidation candidate appeared committed", committed, err)
	}

	scope := externalHash("exact action and context")
	m.afterStep = func(step string) error {
		if step == "external-report-committed" {
			return errors.New("crash before external outbox publication")
		}
		return nil
	}
	report, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "pending", scope, "decision on exact action")
	if err == nil || report.ID == "" {
		t.Fatal("postcommit fault not exercised", report, err)
	}
	if committed, err := m.ExternalReportCommitted(ctx, rt, b, report); err != nil || !committed {
		t.Fatal("durable pending report not confirmed", committed, err)
	}
	if _, err := os.Stat(filepath.Join(b.Root, "outbox", report.ID+".md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("outbox published before recovery", err)
	}
	m.afterStep = nil
	synced, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(synced.Published) != 1 || synced.Published[0] != report.ID ||
		len(synced.Pending) != 1 || synced.Pending[0].DecisionID != report.ID || synced.Pending[0].Scope != scope {
		t.Fatal("durable pending report not recovered exactly", synced, err)
	}
	if _, err := os.Stat(filepath.Join(b.Root, "outbox", report.ID+".md")); err != nil {
		t.Fatal("outbox not recovered", err)
	}
}

func TestExternalCrashBoundariesNeverDuplicateClaim(t *testing.T) {
	for _, step := range []string{"send-draft", "send-intent", "send-inbox", "send-sent", "external-accepted", "external-archived"} {
		t.Run(step, func(t *testing.T) {
			ctx := context.Background()
			m, rt, b := externalFixture(t)
			publishExternal(t, b, "request.md", "request")
			fired := false
			m.afterStep = func(at string) error {
				if at == step && !fired {
					fired = true
					return errors.New("owned crash")
				}
				return nil
			}
			if _, err := m.SyncExternal(ctx, rt, b); err == nil || !fired {
				t.Fatal("fault not exercised")
			}
			m.afterStep = nil
			if _, err := m.SyncExternal(ctx, rt, b); err != nil {
				t.Fatal(err)
			}
			_ = claimExternal(t, m, rt)
			if next, err := m.Claim(ctx, rt, ""); err != nil || next != nil {
				t.Fatal("duplicate claim", err)
			}
			if _, err := m.SyncExternal(ctx, rt, b); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExternalExactDecisionsAndSupersededScopes(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	publishExternal(t, b, "request.md", "request")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	request := claimExternal(t, m, rt)
	pending, err := m.ReportExternal(ctx, rt, b, request.Message.ID, "pending", externalHash("action revision one"), "May I perform action revision one?")
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.ReportExternal(ctx, rt, b, request.Message.ID, "pending", externalHash("action revision two"), "May I perform action revision two?")
	if err != nil {
		t.Fatal(err)
	}
	oldName := decisionFilename(pending.ID, pending.External.Scope, "approve")
	publishExternal(t, b, oldName, "yes")
	if _, err := m.SyncExternal(ctx, rt, b); err == nil {
		t.Fatal("superseded decision accepted")
	}
	if err := os.Remove(filepath.Join(b.Root, "inbox", oldName)); err != nil {
		t.Fatal(err)
	}
	catchup, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(catchup.Pending) != 1 || catchup.Pending[0].DecisionID != second.ID {
		t.Fatalf("bad catch-up: %#v %v", catchup, err)
	}
	name := catchup.Pending[0].ApproveFilename
	publishExternal(t, b, name, "approve only revision two")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ReportExternal(ctx, rt, b, request.Message.ID, "done", "", "premature result before reading answer"); err == nil {
		t.Fatal("terminal result bypassed unread exchange mail")
	}
	answer := claimExternal(t, m, rt)
	if answer.Message.External.DecisionID != second.ID || answer.Message.External.Choice != "approve" {
		t.Fatal("wrong decision correlation")
	}
	answered, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(answered.Pending) != 1 || answered.Pending[0].AnswerMessageID != answer.Message.ID || answered.Pending[0].ApproveFilename != "" {
		t.Fatalf("answered challenge offered another choice: %#v %v", answered, err)
	}
	opposite := catchup.Pending[0].DeclineFilename
	publishExternal(t, b, opposite, "no")
	if _, err := m.SyncExternal(ctx, rt, b); err == nil {
		t.Fatal("conflicting choice accepted")
	}
	if err := os.Remove(filepath.Join(b.Root, "inbox", opposite)); err != nil {
		t.Fatal(err)
	}
	result, err := m.ReportExternal(ctx, rt, b, answer.Message.ID, "done", "", "exact approved action completed")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := m.ReportExternal(ctx, rt, b, answer.Message.ID, "done", "", "exact approved action completed"); err != nil || again.ID != result.ID {
		t.Fatal("answered result retry changed identity", err)
	}
	final, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(final.Pending) != 0 {
		t.Fatal("terminal decision still pending", err)
	}
}

func TestExternalReportCrashBeforeMailCommit(t *testing.T) {
	for _, step := range []string{"send-draft", "send-intent", "send-inbox", "send-sent"} {
		t.Run(step, func(t *testing.T) {
			ctx := context.Background()
			m, rt, b := externalFixture(t)
			publishExternal(t, b, "request.md", "request")
			if _, err := m.SyncExternal(ctx, rt, b); err != nil {
				t.Fatal(err)
			}
			claim := claimExternal(t, m, rt)
			fired := false
			m.afterStep = func(at string) error {
				if at == step && !fired {
					fired = true
					return errors.New("report crash")
				}
				return nil
			}
			first, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "done", "", "terminal exact result")
			if err == nil || !fired {
				t.Fatal("report fault not exercised")
			}
			m.afterStep = nil
			again, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "done", "", "terminal exact result")
			if err != nil || again.ID != first.ID {
				t.Fatal("report retry failed", err)
			}
			entries, err := os.ReadDir(filepath.Join(b.Root, "outbox"))
			if err != nil || len(entries) != 1 {
				t.Fatal("duplicate/missing output", err)
			}
		})
	}
}

func TestExternalRevisedDecisionClosesAllClaimedExchangeMail(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	publishExternal(t, b, "request.md", "request")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	request := claimExternal(t, m, rt)
	var previousAnswer *Claimed
	for _, revision := range []string{"first action", "revised action"} {
		pending, err := m.ReportExternal(ctx, rt, b, request.Message.ID, "pending", externalHash(revision), revision)
		if err != nil {
			t.Fatal(err)
		}
		if previousAnswer != nil {
			if _, err := m.ReportExternal(ctx, rt, b, previousAnswer.Message.ID, "done", "", "stale decision result"); err == nil {
				t.Fatal("stale answer authorized revised action")
			}
		}
		publishExternal(t, b, decisionFilename(pending.ID, pending.External.Scope, "approve"), "approve only "+revision)
		if _, err := m.SyncExternal(ctx, rt, b); err != nil {
			t.Fatal(err)
		}
		previousAnswer = claimExternal(t, m, rt)
	}
	if _, err := m.ReportExternal(ctx, rt, b, previousAnswer.Message.ID, "done", "", "revised action done; earlier answer superseded"); err != nil {
		t.Fatal(err)
	}
	_, _, summary := m.Summary(ctx, rt, b.Node)
	if summary.InboundCount == nil || *summary.InboundCount != 0 {
		t.Fatalf("terminal exchange left claimed mail unanswered: %#v", summary)
	}
}

func TestExternalRestartBindingIsolationAndMissingReceipt(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	publishExternal(t, b, "same.md", "first binding")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	first := claimExternal(t, m, rt)
	other := b
	other.Root = filepath.Join(filepath.Dir(b.Root), "separate")
	if _, err := m.SyncExternal(ctx, rt, other); err != nil {
		t.Fatal(err)
	}
	publishExternal(t, other, "same.md", "other binding")
	if _, err := m.SyncExternal(ctx, rt, other); err != nil {
		t.Fatal(err)
	}
	second := claimExternal(t, m, rt)
	if first.Message.ID == second.Message.ID {
		t.Fatal("binding identity collision")
	}
	if _, err := m.ReportExternal(ctx, rt, other, first.Message.ID, "done", "", "foreign report"); err == nil {
		t.Fatal("foreign exchange report accepted")
	}
	rt.snapshot.Caller.Owner.Incarnation = "replacement-native-incarnation"
	rt.snapshot.Bindings = []Binding{rt.snapshot.Caller}
	rt.state = Dead
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal("same persistent binding did not survive native restart", err)
	}
	if next, err := m.Claim(ctx, rt, ""); err != nil || next != nil {
		t.Fatal("restart replayed consumed mail", err)
	}
	if err := os.Remove(strings.TrimSuffix(first.Path, ".md") + ".pop.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SyncExternal(ctx, rt, b); err == nil {
		t.Fatal("missing claim receipt hidden")
	}
}

func TestExternalLocalLockAndInternalStateContainment(t *testing.T) {
	m, rt, b := externalFixture(t)
	root, lock, err := openExternalRoot(b)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.SyncExternal(context.Background(), rt, b)
	_ = lock.Close()
	_ = root.Close()
	if !errors.Is(err, ErrBusy) {
		t.Fatal("concurrent external mutation did not stop at admission", err)
	}
	b.Root = filepath.Join(m.Store.StateRoot, "external")
	if _, err := m.SyncExternal(context.Background(), rt, b); err == nil {
		t.Fatal("overlapping state root accepted")
	}
}

func TestExternalRejectsUnsafeFilesAndForeignBindings(t *testing.T) {
	for _, kind := range []string{"symlink", "hardlink", "directory", "public", "large", "invalid-utf8", "bad-name", "fake-decision"} {
		t.Run(kind, func(t *testing.T) {
			m, rt, b := externalFixture(t)
			p := filepath.Join(b.Root, "inbox", "request.md")
			switch kind {
			case "symlink":
				if err := os.Symlink(filepath.Join(b.Root, "binding.json"), p); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(filepath.Join(b.Root, "binding.json"), p); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(p, 0o700); err != nil {
					t.Fatal(err)
				}
			case "public":
				if err := os.WriteFile(p, []byte("request"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(p, 0o644); err != nil {
					t.Fatal(err)
				}
			case "large":
				publishExternal(t, b, "request.md", strings.Repeat("a", 32*1024+1))
			case "invalid-utf8":
				publishExternal(t, b, "request.md", string([]byte{255}))
			case "bad-name":
				publishExternal(t, b, "bad name.md", "request")
			case "fake-decision":
				publishExternal(t, b, "answer--fake.md", "proceed")
			}
			if _, err := m.SyncExternal(context.Background(), rt, b); err == nil {
				t.Fatal("unsafe input accepted")
			}
			if c, err := m.Claim(context.Background(), rt, ""); err != nil || c != nil {
				t.Fatal("unsafe input delivered", err)
			}
		})
	}
	m, rt, b := externalFixture(t)
	other := b
	other.Node = "peer"
	if _, err := m.SyncExternal(context.Background(), rt, other); err == nil {
		t.Fatal("foreign node accepted")
	}
	other = b
	other.Workspace = "~/other"
	if _, err := m.SyncExternal(context.Background(), rt, other); err == nil {
		t.Fatal("foreign workspace accepted")
	}
	other = b
	other.Session = "other"
	if _, err := m.SyncExternal(context.Background(), rt, other); err == nil {
		t.Fatal("foreign session accepted")
	}
	other = b
	other.Root = filepath.Join(filepath.Dir(b.Root), "alias")
	if err := os.Symlink(b.Root, other.Root); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SyncExternal(context.Background(), rt, other); err == nil {
		t.Fatal("aliased root accepted")
	}
}

func TestExternalProjectionPreservesDeliveryState(t *testing.T) {
	const id = "m-20260101T000000.000000000Z-Ab12Cd"
	const body = "PanePals synthetic report.\n"
	const changed = "PanePals synthetic report changed.\n"
	digest := externalHash(body) + "\n"
	for _, tc := range []struct {
		name    string
		outbox  string
		claim   string
		sent    string
		want    string
		wantErr bool
	}{
		{name: "pending", want: body},
		{name: "retryable", outbox: body, want: body},
		{name: "unknown", outbox: body, claim: digest, want: body},
		{name: "missing original is still held", claim: digest},
		{name: "confirmed", sent: body},
		{name: "confirmed before claim cleanup", claim: digest, sent: body},
		{name: "same sent and existing outbox", outbox: body, sent: body, want: body},
		{name: "changed sent", outbox: body, sent: changed, want: body, wantErr: true},
		{name: "changed original", outbox: changed, claim: digest, want: changed, wantErr: true},
		{name: "changed claim", outbox: body, claim: externalHash(changed) + "\n", want: body, wantErr: true},
		{name: "malformed claim", outbox: body, claim: strings.TrimSpace(digest), want: body, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			temp, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			b := ExternalBinding{Root: filepath.Join(temp, "a"), Workspace: "~/repo", Session: "team", Node: "worker", Destination: "synthetic-slack-a"}
			run := func(b ExternalBinding, outbox, claim, sent, want string, wantErr bool) {
				t.Helper()
				root, lock, err := openExternalRoot(b)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = lock.Close(); _ = root.Close() }()
				out, err := privateDir(root, "outbox", false)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = out.Close() }()
				pendingPath := "outbox/" + id + ".md"
				claimPath := "outbox/." + id + ".claim"
				sentPath := "sent/" + id + ".md"
				legacyPath := "outbox/.slack-sent-" + id
				if sent != "" {
					if err := root.Mkdir("sent", 0o700); err != nil {
						t.Fatal(err)
					}
				}
				for name, content := range map[string]string{pendingPath: outbox, claimPath: claim, sentPath: sent} {
					if content != "" {
						if err := root.WriteFile(name, []byte(content), 0o600); err != nil {
							t.Fatal(err)
						}
					}
				}
				if err := root.WriteFile(legacyPath, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				for range 2 {
					err := projectExternalReport(root, out, b, id, []byte(body))
					if (err != nil) != wantErr {
						t.Fatalf("projection error = %v, want conflict %v", err, wantErr)
					}
				}
				for name, expected := range map[string]string{pendingPath: want, claimPath: claim, sentPath: sent} {
					got, err := root.ReadFile(name)
					if expected == "" {
						if !errors.Is(err, os.ErrNotExist) {
							t.Fatalf("%s unexpectedly exists: %q, %v", name, got, err)
						}
					} else if err != nil || string(got) != expected {
						t.Fatalf("%s = %q, %v; want %q", name, got, err, expected)
					}
				}
				if got, err := root.ReadFile(legacyPath); err != nil || len(got) != 0 {
					t.Fatalf("legacy marker changed: %q, %v", got, err)
				}
			}
			run(b, tc.outbox, tc.claim, tc.sent, tc.want, tc.wantErr)
			b.Root, b.Destination = filepath.Join(temp, "b"), "synthetic-slack-b"
			run(b, "", "", "", body, false)
		})
	}
}

func TestExternalDeliveryReplaysAllReportProducers(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixtureFor(t, "synthetic-slack-a")
	publishExternal(t, b, "fixture-request.md", "synthetic inbound\n")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	input := claimExternal(t, m, rt).Message
	const body = "PanePals synthetic report.\n"
	report, err := m.ReportExternal(ctx, rt, b, input.ID, "done", "", body)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := m.ReplyRemote(ctx, rt, b, input.ID, body)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := m.SendRemote(ctx, rt, b, "", body)
	if err != nil {
		t.Fatal(err)
	}
	original := []Message{report, reply, fresh}
	moveToSent := func() {
		t.Helper()
		root, lock, err := openExternalRoot(b)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = lock.Close(); _ = root.Close() }()
		if err := root.Mkdir("sent", 0o700); err != nil {
			t.Fatal(err)
		}
		for _, msg := range original {
			if err := root.Rename("outbox/"+msg.ID+".md", "sent/"+msg.ID+".md"); err != nil {
				t.Fatal(err)
			}
		}
	}
	seedClaims := func() {
		root, lock, err := openExternalRoot(b)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = lock.Close(); _ = root.Close() }()
		outbox, err := privateDir(root, "outbox", false)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = outbox.Close() }()
		for _, msg := range original {
			raw, err := outbox.ReadFile(msg.ID + ".md")
			if err != nil || string(raw) != externalReportText(msg) {
				t.Fatalf("original %s: %q, %v", msg.ID, raw, err)
			}
			if err := ensureExternalText(outbox, "."+msg.ID+".claim", []byte(externalHash(string(raw))+"\n")); err != nil {
				t.Fatal(err)
			}
		}
	}
	seedClaims()
	restarted := Mail{Store: m.Store}
	replay := func() {
		t.Helper()
		if got, err := restarted.ReportExternal(ctx, rt, b, input.ID, "done", "", body); err != nil || got.ID != report.ID {
			t.Fatalf("report retry = %s, %v; want %s", got.ID, err, report.ID)
		}
		if got, err := restarted.ReplyRemote(ctx, rt, b, input.ID, body); err != nil || got.ID != reply.ID {
			t.Fatalf("remote reply retry = %s, %v; want %s", got.ID, err, reply.ID)
		}
		for range 2 {
			if _, err := restarted.SyncExternal(ctx, rt, b); err != nil {
				t.Fatal(err)
			}
		}
	}
	replay()
	for _, msg := range original {
		outbox := filepath.Join(b.Root, "outbox")
		raw, err := os.ReadFile(filepath.Join(outbox, msg.ID+".md"))
		if err != nil || string(raw) != externalReportText(msg) {
			t.Fatalf("marked original %s changed: %q, %v", msg.ID, raw, err)
		}
		claim, err := os.ReadFile(filepath.Join(outbox, "."+msg.ID+".claim"))
		if err != nil || string(claim) != externalHash(string(raw))+"\n" {
			t.Fatalf("claim %s changed: %q, %v", msg.ID, claim, err)
		}
	}
	moveToSent()
	replay()
	for _, msg := range original {
		if _, err := os.Lstat(filepath.Join(b.Root, "outbox", msg.ID+".md")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("sent report %s republished: %v", msg.ID, err)
		}
		got, err := os.ReadFile(filepath.Join(b.Root, "sent", msg.ID+".md"))
		if err != nil || string(got) != externalReportText(msg) {
			t.Fatalf("sent report %s modified: %q, %v", msg.ID, got, err)
		}
	}
	retained := remoteReports(t, restarted, rt, b)
	if len(retained) != len(original) {
		t.Fatalf("retained %d reports, want %d", len(retained), len(original))
	}
	for i, msg := range original {
		if !sameMessage(retained[i], msg) || retained[i].Body != msg.Body {
			t.Fatalf("retained native report %s changed: %#v", msg.ID, retained[i])
		}
	}
	got, err := os.ReadFile(filepath.Join(b.Root, "read", "fixture-request.md"))
	if err != nil || string(got) != "synthetic inbound\n" {
		t.Fatalf("claimed input changed: %q, %v", got, err)
	}
}
