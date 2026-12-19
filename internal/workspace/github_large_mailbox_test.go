package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/githubsync"
)

type largeMailboxGithubClient struct {
	fresh    bool
	failPost bool
	posts    []string
}

func (c *largeMailboxGithubClient) Get(_ context.Context, endpoint, _ string) (githubsync.Response, error) {
	if endpoint == "user" {
		return githubsync.Response{Status: 200, Body: []byte(`{"id":123}`)}, nil
	}
	if !strings.Contains(endpoint, "?") {
		return githubsync.Response{Status: 200, Body: []byte(`{"full_name":"fixture/repo","private":true,"visibility":"private"}`)}, nil
	}
	body := `[{"id":1,"body":"seed","created_at":"2026-12-09T00:00:00Z"}`
	if c.fresh {
		body += `,{"id":11,"body":"exact new request","created_at":"2026-12-09T00:00:01Z"}`
	}
	body += `]`
	return githubsync.Response{Status: 200, Body: []byte(body)}, nil
}

func (c *largeMailboxGithubClient) Post(_ context.Context, _ string, body []byte) (githubsync.Response, error) {
	c.posts = append(c.posts, string(body))
	if c.failPost {
		c.failPost = false
		return githubsync.Response{Status: 500}, nil
	}
	return githubsync.Response{Status: 201, Body: []byte(`{"id":9001}`)}, nil
}

type largeMailboxGithubChannel struct {
	mail    Mail
	rt      externalTestRuntime
	binding ExternalBinding
}

type interruptedGithubIntakeChannel struct {
	largeMailboxGithubChannel
	failOnce bool
}

func TestExternalReportsRealWorkspaceLockBoundary(t *testing.T) {
	ctx := context.Background()
	mail, rt, binding := externalFixture(t)
	publishExternal(t, binding, "one.md", "question")
	if result, err := mail.SyncExternal(ctx, rt, binding); err != nil || len(result.Accepted) != 1 {
		t.Fatalf("accept report source: %+v %v", result, err)
	}
	claim := claimExternal(t, mail, rt)
	if _, err := mail.ReportExternal(ctx, rt, binding, claim.Message.ID, "done", "", "answer"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := rt.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name, err := validateSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	holder, err := os.OpenFile(filepath.Join(mail.Store.StateRoot, "locks", name+".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if reports, err := mail.ExternalReports(ctx, rt, binding); !errors.Is(err, ErrBusy) || len(reports) != 0 {
		t.Fatalf("Reports crossed held workspace lock: %v %v", reports, err)
	}
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if reports, err := mail.ExternalReports(ctx, rt, binding); err != nil || len(reports) != 1 || reports[0].Body != "answer" {
		t.Fatalf("Reports after lock release: %v %v", reports, err)
	}
}

func (c *interruptedGithubIntakeChannel) Intake(ctx context.Context) error {
	if c.failOnce {
		c.failOnce = false
		return errors.New("interrupted before durable READ intake")
	}
	return c.largeMailboxGithubChannel.Intake(ctx)
}

func TestGithubSyncQuietPassRecoversDurableReadAfterInterruptedIntake(t *testing.T) {
	ctx := context.Background()
	mail := mailFixture(t)
	rt := externalTestRuntime{storageRuntime()}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binding := ExternalBinding{Root: filepath.Join(root, "external"), Workspace: "~/repo", Session: "team", Node: "worker", GitHub: true}
	if _, err := mail.SyncExternal(ctx, rt, binding); err != nil {
		t.Fatal(err)
	}
	issue, err := githubsync.ParseIssueURL("https://github.com/fixture/repo/issues/7")
	if err != nil {
		t.Fatal(err)
	}
	client := &largeMailboxGithubClient{}
	channel := &interruptedGithubIntakeChannel{largeMailboxGithubChannel: largeMailboxGithubChannel{mail, rt, binding}, failOnce: false}
	options := githubsync.Options{
		Issue: issue, StatePath: filepath.Join(t.TempDir(), "state", "7.json"),
		BindingPath: filepath.Join(t.TempDir(), "bindings", "issue.json"),
		Client:      client, Channel: channel, Now: func() time.Time { return time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC) }, Stderr: io.Discard,
	}
	if first, err := githubsync.Run(ctx, options); err != nil || first.Delivered != 0 {
		t.Fatalf("seed pass: %+v %v", first, err)
	}
	client.fresh = true
	channel.failOnce = true
	if delivered, err := githubsync.Run(ctx, options); err == nil || delivered.Delivered != 1 {
		t.Fatalf("interrupted pass: %+v %v", delivered, err)
	}
	quiet, err := githubsync.Run(ctx, options)
	if err != nil || quiet.Delivered != 0 || quiet.Posted != 0 {
		t.Fatalf("quiet recovery: %+v %v", quiet, err)
	}
	claim := claimExternal(t, mail, rt)
	if claim.Message.Body != "exact new request" || claim.Message.External == nil || claim.Message.External.Filename != "11.md" {
		t.Fatalf("wrong recovered READ: %+v", claim.Message)
	}
	if _, err := mail.ReportExternal(ctx, rt, binding, claim.Message.ID, "done", "", "exact answer"); err != nil {
		t.Fatal(err)
	}
	posted, err := githubsync.Run(ctx, options)
	if err != nil || posted.Delivered != 0 || posted.Posted != 1 || len(client.posts) != 1 ||
		client.posts[0] != "to https://github.com/fixture/repo/issues/7#issuecomment-11\n\nexact answer" {
		t.Fatalf("exact recovered reply: %+v %v (%v)", posted, err, client.posts)
	}
	again, err := githubsync.Run(ctx, options)
	if err != nil || again.Posted != 0 || len(client.posts) != 1 {
		t.Fatalf("duplicate reply after recovery: %+v %v (%v)", again, err, client.posts)
	}
}

func (c largeMailboxGithubChannel) Deliver(ctx context.Context, name string, body []byte) (bool, error) {
	return c.mail.DeliverExternalInput(ctx, c.rt, c.binding, name, body)
}

func (c largeMailboxGithubChannel) Intake(ctx context.Context) error {
	_, err := c.mail.SyncExternal(ctx, c.rt, c.binding)
	return err
}

func (c largeMailboxGithubChannel) Reports(ctx context.Context) ([]githubsync.Report, error) {
	stored, err := c.mail.ExternalReports(ctx, c.rt, c.binding)
	if err != nil {
		return nil, err
	}
	reports := make([]githubsync.Report, 0, len(stored))
	for _, r := range stored {
		reports = append(reports, githubsync.Report{ID: r.ID, Body: r.Body, SourceFile: r.SourceFile, Fresh: r.Fresh, FreshIssue: r.FreshIssue, CreatedAt: r.CreatedAt})
	}
	return reports, nil
}

func TestGithubSyncLargeMailboxExactReplyAndUncertainPostHeld(t *testing.T) {
	ctx := context.Background()
	mail := mailFixture(t)
	rt := externalTestRuntime{storageRuntime()}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binding := ExternalBinding{Root: filepath.Join(root, "external"), Workspace: "~/repo", Session: "team", Node: "worker", GitHub: true}
	if _, err := mail.SyncExternal(ctx, rt, binding); err != nil {
		t.Fatal(err)
	}
	sample := sendMail(t, mail)
	sample.Body = "unrelated native mail"
	sent := filepath.Dir(mailPath(mail, "worker", "sent", sample.ID))
	for i := 0; i < 4097; i++ {
		sample.ID = fmt.Sprintf("m-%032x", i)
		sample.InputRequestID = fmt.Sprintf("ireq_%032x", i)
		raw, err := encodeMessage(sample)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sent, sample.ID+".md"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	issue, err := githubsync.ParseIssueURL("https://github.com/fixture/repo/issues/7")
	if err != nil {
		t.Fatal(err)
	}
	client := &largeMailboxGithubClient{}
	channel := largeMailboxGithubChannel{mail, rt, binding}
	now := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	options := githubsync.Options{
		Issue: issue, StatePath: filepath.Join(t.TempDir(), "state", "7.json"),
		BindingPath: filepath.Join(t.TempDir(), "bindings", "issue.json"),
		Client:      client, Channel: channel, Now: func() time.Time { return now }, Stderr: io.Discard,
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	quietStart := time.Now()
	first, err := githubsync.Run(ctx, options)
	quietElapsed := time.Since(quietStart)
	runtime.ReadMemStats(&after)
	t.Logf("4098-sent-entry first quiet pass: elapsed=%s allocated=%d bytes", quietElapsed, after.TotalAlloc-before.TotalAlloc)
	if err != nil || first.Delivered != 0 || first.Posted != 0 {
		t.Fatalf("quiet pass: %+v %v", first, err)
	}
	client.fresh = true
	delivered, err := githubsync.Run(ctx, options)
	if err != nil || delivered.Delivered != 1 {
		t.Fatalf("fresh delivery: %+v %v", delivered, err)
	}
	claim := claimExternal(t, mail, rt)
	if claim.Message.Body != "exact new request" || claim.Message.External == nil || claim.Message.External.Filename != "11.md" || !claim.Message.External.GitHub {
		t.Fatalf("wrong claimed Issue request: %+v", claim.Message)
	}
	report, err := mail.ReportExternal(ctx, rt, binding, claim.Message.ID, "done", "", "exact answer")
	if err != nil || report.External.Filename != "11.md" {
		t.Fatalf("wrong exact reply: %+v %v", report, err)
	}
	client.failPost = true
	failed, err := githubsync.Run(ctx, options)
	if err != nil || failed.Posted != 0 || failed.Skipped == "" || len(client.posts) != 1 {
		t.Fatalf("failed post: %+v %v (%d attempts)", failed, err, len(client.posts))
	}
	now = now.Add(2 * time.Minute)
	held, err := githubsync.Run(ctx, options)
	if err != nil || held.Posted != 0 || len(client.posts) != 1 || client.posts[0] != "to https://github.com/fixture/repo/issues/7#issuecomment-11\n\nexact answer" {
		t.Fatalf("uncertain post was retried: %+v %v (%v)", held, err, client.posts)
	}
	again, err := githubsync.Run(ctx, options)
	if err != nil || again.Posted != 0 || len(client.posts) != 1 {
		t.Fatalf("duplicate post: %+v %v (%d attempts)", again, err, len(client.posts))
	}
}
