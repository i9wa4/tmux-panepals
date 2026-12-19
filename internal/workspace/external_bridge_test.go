package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestGitHubReplyRoutesToConfirmedLiveOriginalSender(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	b.GitHub = true
	b.Root = filepath.Join(filepath.Dir(b.Root), "github-replies")
	b.Senders = []string{"peer"}
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	worker := rt.snapshot.Caller
	peer := worker
	peer.Role, peer.Owner.Pane = "peer", "%2"
	rt.snapshot.Bindings = []Binding{worker, peer}
	rt.snapshot.Caller = peer
	issueA := "https://github.com/o/r/issues/7"
	sent, err := m.SendRemote(ctx, rt, b, issueA, "original")
	if err != nil {
		t.Fatal(err)
	}
	rt.snapshot.Caller = worker
	text := []byte("to " + issueA + "#issuecomment-501\n\nreply")
	if wrote, err := m.DeliverExternalReplyForIssue(ctx, rt, b, "601.md", text, issueA, sent.ID); err != nil || !wrote {
		t.Fatalf("deliver confirmed reply: %v %v", wrote, err)
	}
	synced, err := m.SyncExternal(ctx, rt, b)
	if err != nil || len(synced.Accepted) != 1 {
		t.Fatalf("intake: %+v %v", synced, err)
	}
	id := synced.Accepted[0].MessageID
	if _, err := os.Stat(mailPath(m, "peer", "inbox", id)); err != nil {
		t.Fatalf("original sender did not receive reply: %v", err)
	}
	if _, err := os.Stat(mailPath(m, "worker", "inbox", id)); !os.IsNotExist(err) {
		t.Fatalf("reply leaked to interface: %v", err)
	}
	if wrote, err := m.DeliverExternalReplyForIssue(ctx, rt, b, "601.md", text, "https://github.com/o/r/issues/8", sent.ID); err == nil || wrote {
		t.Fatalf("accepted cross-Issue attribution: %v %v", wrote, err)
	}
	rt.snapshot.Bindings = []Binding{worker}
	if wrote, err := m.DeliverExternalReplyForIssue(ctx, rt, b, "602.md", text, issueA, sent.ID); err != nil || !wrote {
		t.Fatalf("second delivery: %v %v", wrote, err)
	}
	if _, err := m.SyncExternal(ctx, rt, b); err == nil || !strings.Contains(err.Error(), "no longer authorized") {
		t.Fatalf("retired sender received reply: %v", err)
	}
}

func TestGitHubInputKeepsOriginalIssueAcrossReservationMove(t *testing.T) {
	ctx := context.Background()
	m, rt, b := externalFixture(t)
	b.GitHub = true
	b.Root = filepath.Join(filepath.Dir(b.Root), "github")
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	issueA := "https://github.com/o/r/issues/7"
	issueB := "https://github.com/o/r/issues/8"
	if wrote, err := m.DeliverExternalInputForIssue(ctx, rt, b, "4242.md", []byte("A comment"), issueA); err != nil || !wrote {
		t.Fatalf("Issue A delivery: %v %v", wrote, err)
	}
	if wrote, err := m.DeliverExternalInputForIssue(ctx, rt, b, "4242.md", []byte("B comment"), issueB); err == nil || wrote {
		t.Fatalf("same comment ID was reassigned to B before intake: %v %v", wrote, err)
	}
	if _, err := m.SyncExternal(ctx, rt, b); err != nil {
		t.Fatal(err)
	}
	claim := claimExternal(t, m, rt)
	if claim.Message.External == nil || claim.Message.External.ParentIssue != issueA {
		t.Fatalf("claimed source lost Issue A: %+v", claim.Message.External)
	}
	if _, err := m.ReportExternal(ctx, rt, b, claim.Message.ID, "done", "", "A reply"); err != nil {
		t.Fatal(err)
	}
	reports, err := m.ExternalReports(ctx, rt, b)
	if err != nil || len(reports) != 1 || reports[0].ParentIssue != issueA {
		t.Fatalf("report lost Issue A: %+v %v", reports, err)
	}
	if wrote, err := m.DeliverExternalInputForIssue(ctx, rt, b, "4242.md", []byte("B comment"), issueB); err == nil || wrote {
		t.Fatalf("archived comment ID was reassigned to B: %v %v", wrote, err)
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
