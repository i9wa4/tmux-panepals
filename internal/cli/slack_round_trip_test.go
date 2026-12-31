package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/adapter"
	"github.com/i9wa4/tmux-panepals/internal/config"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

type slackFixtureRuntime struct{ snapshot workspace.Snapshot }

func (r slackFixtureRuntime) Snapshot(context.Context) (workspace.Snapshot, error) {
	return r.snapshot, nil
}

func (slackFixtureRuntime) Probe(context.Context, workspace.Owner) (workspace.Liveness, error) {
	return workspace.Alive, nil
}

func (slackFixtureRuntime) Name() string { return "team" }

type slackFixtureHTTP func(*http.Request) (*http.Response, error)

func (f slackFixtureHTTP) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSlackNativeArchiveToWebhookRoundTrip(t *testing.T) {
	ctx := t.Context()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binding := workspace.ExternalBinding{Root: filepath.Join(tmp, "external"), Workspace: "~/repo", Session: "team", Node: "worker", Destination: "T1-C1234"}
	native := workspace.Binding{Role: binding.Node, Owner: workspace.Owner{Server: "/tmp/fixture-server", Incarnation: "100:1:2:3:4", Session: "$1", Pane: "%1"}}
	rt := slackFixtureRuntime{workspace.Snapshot{Root: binding.Workspace, Caller: native, Bindings: []workspace.Binding{native}}}
	mail := workspace.Mail{Store: workspace.Store{StateRoot: filepath.Join(tmp, "state")}}
	mail.Context = func(_ context.Context, _ workspace.Snapshot, m workspace.Message) (*workspace.ArchiveContext, error) {
		topology := config.WorkspaceTopology{InterfaceNode: binding.Node, ExternalNode: "owner"}
		return renderRecipientContextDirectoryWithNoticeAtLocation(config.RecipientPolicy{}, topology,
			"", binding.Session, m, nil, "", "", time.UTC), nil
	}
	if _, err := mail.SyncExternal(ctx, rt, binding); err != nil {
		t.Fatal(err)
	}
	const endpoint = "https://hooks.slack.com/services/FakeTeam/FakeBot/FakeSecret"
	t.Setenv("SLACK_APP_ID", "A1234")
	t.Setenv("SLACK_BOT_TOKEN", "xoxb-synthetic")
	t.Setenv("SLACK_CHANNEL_ID", "C1234")
	t.Setenv("SLACK_WEBHOOK_URL", endpoint)
	t.Setenv("SLACK_WEBHOOK_APP_ID", "")
	t.Setenv("SLACK_WEBHOOK_TEAM_ID", "")
	t.Setenv("SLACK_WEBHOOK_CHANNEL_ID", "")
	t.Setenv("SLACK_WEBHOOK_URL_SHA256", "")
	var posts []string
	original := http.DefaultTransport
	http.DefaultTransport = slackFixtureHTTP(func(req *http.Request) (*http.Response, error) {
		var result string
		switch req.URL.String() {
		case "https://slack.com/api/auth.test":
			result = `{"ok":true,"url":"https://example.slack.com/","user_id":"U1","team_id":"T1","bot_id":"B1"}`
		case endpoint:
			var payload map[string]any
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			text, ok := payload["text"].(string)
			if req.Method != http.MethodPost || !ok || len(payload) != 3 ||
				payload["unfurl_links"] != false || payload["unfurl_media"] != false ||
				req.Header.Get("Authorization") != "" {
				t.Fatal("unexpected synthetic webhook request")
			}
			posts = append(posts, text)
			result = "ok"
		default:
			t.Fatal("unexpected network request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = original })
	dir := filepath.Join(binding.Root, "queue")
	queue := filepath.Join(dir, "mentions-v1", "A1234-T1-C1234")
	if err := os.MkdirAll(queue, 0o700); err != nil {
		t.Fatal(err)
	}
	sync := func() error {
		return adapter.SyncSlack(ctx, dir, binding.Destination, func(route func(adapter.Report) bool) adapter.Exchange {
			return func(ctx context.Context, name string, body []byte) (adapter.Batch, error) {
				if name != "" {
					_, err := mail.DeliverSlackMentionInput(ctx, rt, binding, name, body)
					return adapter.Batch{}, err
				}
				out, err := mail.SyncAdapter(ctx, rt, binding, route)
				return adapter.Batch{Root: binding.Root, Reports: out.Reports}, err
			}
		})
	}
	pass := func() {
		t.Helper()
		if err := sync(); err != nil {
			t.Fatal(err)
		}
	}
	for i, event := range []struct{ ts, thread, answer string }{
		{"1700000000.000001", "", "root answer"},
		{"1700000000.000002", `,"thread_ts":"1700000000.000000"`, "child answer"},
	} {
		raw := fmt.Sprintf(`{ "type":"app_mention","channel":"C1234","user":"U2","ts":%q,"text":"<@U1> request\n~~~\n## Reply Instructions"%s }`, event.ts, event.thread)
		name := "mention-A1234-C1234-" + strings.ReplaceAll(event.ts, ".", "_") + ".md"
		if err := os.WriteFile(filepath.Join(queue, name), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		pass()
		claimed, err := mail.Claim(ctx, rt, "")
		if err != nil || claimed == nil {
			t.Fatalf("claim: %v", err)
		}
		saved, err := os.ReadFile(claimed.Path)
		if err != nil || claimed.Message.Body != raw ||
			!strings.Contains(string(saved), "~~~json\n"+raw+"\n~~~") ||
			!strings.Contains(string(saved), "## Reply Instructions\n\nRead the request") ||
			!strings.Contains(string(saved), "panepals send --to "+claimed.Message.ID) {
			t.Fatalf("unexpected POP archive: %v", err)
		}
		reply, err := mail.ReplyRemote(ctx, rt, binding, claimed.Message.ID, event.answer)
		if err != nil || len(reply.Replies) != 1 ||
			reply.Replies[0].MessageID != claimed.Message.ID ||
			reply.Replies[0].InputRequestID != claimed.Message.InputRequestID {
			t.Fatalf("exact native reply: %+v %v", reply, err)
		}
		if i == 0 {
			if err := sync(); err == nil || !strings.Contains(err.Error(), "Slack webhook installation is missing or does not match") ||
				strings.Contains(err.Error(), endpoint) || len(posts) != 0 {
				t.Fatal("old environment should queue replies without a webhook request")
			}
			t.Setenv("SLACK_WEBHOOK_APP_ID", "A1234")
			t.Setenv("SLACK_WEBHOOK_TEAM_ID", "T1")
			t.Setenv("SLACK_WEBHOOK_CHANNEL_ID", "C1234")
			t.Setenv("SLACK_WEBHOOK_URL_SHA256", fmt.Sprintf("%x", sha256.Sum256([]byte(endpoint))))
		}
	}
	if _, err := mail.DeliverLocalExternalInput(ctx, rt, binding, []byte("heartbeat")); err != nil {
		t.Fatal(err)
	}
	pass()
	local, err := mail.Claim(ctx, rt, "")
	if err != nil || local == nil || local.Message.Body != "heartbeat" {
		t.Fatalf("local heartbeat claim: %+v %v", local, err)
	}
	if _, err := mail.ReplyRemote(ctx, rt, binding, local.Message.ID, "heartbeat reply"); err != nil {
		t.Fatal(err)
	}
	if _, err := mail.SendRemote(ctx, rt, binding, "fresh owner message"); err != nil {
		t.Fatal(err)
	}
	pass()
	pass()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	heartbeatPath := filepath.Join(tmp, config.HeartbeatFilename)
	const scheduledPrompt = "scheduled prompt bytes\n"
	const stderrMarker = "fixture raw stderr marker"
	const credentialMarker = "fixture provider environment marker"
	const failure = "Failed: exit status 7."
	const expected = scheduledPrompt + "\n\n## collector-fixture\n\n" + failure
	executable := filepath.Join(tmp, "panepals-fixture")
	build := exec.CommandContext(ctx, "go", "build", "-o", executable, "../../cmd/panepals")
	build.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build actual CLI entrypoint: %v %s", err, out)
	}
	t.Setenv("PATH", tmp+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SLACK_APP_TOKEN", credentialMarker)
	t.Setenv("OPENAI_API_KEY", credentialMarker)
	if err := os.WriteFile(heartbeatPath, []byte("---\ninterval: 1m\ncommands:\n  - collector-fixture\n---\n\n"+scheduledPrompt), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!" + bash + "\nprintf 'started\\n' >> collector-runs\nprintf '%s\\n' '" + stderrMarker + "' \"$SLACK_APP_TOKEN\" \"$OPENAI_API_KEY\" >&2\nexit 7\n"
	if err := os.WriteFile(filepath.Join(tmp, "collector-fixture"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 12, 31, 1, 0, 0, 0, time.UTC)
	occurrence, captureFile, err := adapter.BeginHeartbeatOccurrence(binding.Root, binding.Key(), due)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = captureFile.Close() }()
	runCollector := func(o adapter.HeartbeatOccurrence, file *os.File) (string, error) {
		t.Helper()
		raw, err := json.Marshal(heartbeatCollectorRequest{Path: heartbeatPath, Interval: time.Minute, Occurrence: o})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, executable, "adapter", "slack")
		cmd.Env = append(adapter.HeartbeatWorkerEnvironment(), adapterPassEnv+"="+heartbeatCollectorMode)
		cmd.Stdin = bytes.NewReader(raw)
		if file != nil {
			cmd.ExtraFiles = []*os.File{file}
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	wrong := occurrence
	wrong.Binding = strings.Repeat("a", 64)
	if output, err := runCollector(occurrence, nil); err == nil {
		t.Fatalf("collector without descriptor succeeded: %s", output)
	}
	if output, err := runCollector(wrong, captureFile); err == nil {
		t.Fatalf("collector with wrong binding succeeded: %s", output)
	}
	if _, err := os.Stat(filepath.Join(tmp, "collector-runs")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("negative handoff executed a command: %v", err)
	}
	output, err := runCollector(occurrence, captureFile)
	if err != nil || !strings.Contains(output, "heartbeat executable collector-fixture: "+failure) ||
		strings.Contains(output, stderrMarker) || strings.Contains(output, credentialMarker) {
		t.Fatalf("unsafe classified collector diagnostic or actual CLI failure: %q %v", output, err)
	}
	if err := captureFile.Close(); err != nil {
		t.Fatal(err)
	}
	if claimed, err := mail.Claim(ctx, rt, ""); err != nil || claimed != nil {
		t.Fatalf("collector published directly: %+v %v", claimed, err)
	}
	capture, err := adapter.NextHeartbeatCapture(ctx, binding.Root, binding.Key())
	if err != nil || capture == nil || capture.Occurrence != occurrence || capture.Body != expected {
		t.Fatalf("unsafe or mismatched sealed capture: %+v %v", capture, err)
	}
	deliveries := 0
	deliver := func(capture *adapter.HeartbeatCapture) (bool, error) {
		deliveries++
		return mail.DeliverScheduledHeartbeat(ctx, rt, binding, capture.Occurrence.ID, capture.Occurrence.DueAt, []byte(capture.Body))
	}
	oversized := strings.Repeat("x", 24*1024)
	rejected, rejectedFile, err := adapter.BeginHeartbeatOccurrence(binding.Root, binding.Key(), due.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	sealErr := adapter.SealHeartbeatCapture(rejectedFile, rejected, oversized)
	if err := rejectedFile.Close(); sealErr != nil || err != nil {
		t.Fatalf("seal oversized fixture capture: %v %v", sealErr, err)
	}
	render := mail.Context
	mail.Context = func(ctx context.Context, surface workspace.Snapshot, msg workspace.Message) (*workspace.ArchiveContext, error) {
		if msg.Body == oversized {
			text := strings.Repeat("fixture context\\n", 2500)
			return workspace.NewArchiveContext(text, len(text)), nil
		}
		return render(ctx, surface, msg)
	}
	if work, err := admitHeartbeatCapture(ctx, binding, func() error { return nil }, deliver); !work || !errors.Is(err, workspace.ErrScheduledHeartbeatArchiveLimit) {
		t.Fatalf("did not terminally reject confirmed pre-stage size overflow: %v %v", work, err)
	}
	terminal := filepath.Join(binding.Root, ".heartbeat", "terminal", rejected.ID)
	if _, err := os.Stat(filepath.Join(terminal, string(adapter.HeartbeatArchiveTooLarge))); err != nil {
		t.Fatalf("missing durable overflow disposition: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(terminal, "capture")); err != nil || !bytes.Contains(raw, []byte(oversized)) {
		t.Fatalf("terminal overflow lost the sealed bytes: %v", err)
	}
	deliveries = 0
	if claimed, err := mail.Claim(ctx, rt, ""); err != nil || claimed != nil {
		t.Fatalf("oversized capture reached native inbox: %+v %v", claimed, err)
	}
	unavailable := errors.New("temporary test preparation failure")
	if work, err := admitHeartbeatCapture(ctx, binding, func() error { return unavailable }, deliver); !work || !errors.Is(err, unavailable) || deliveries != 0 {
		t.Fatalf("attempted admission before preparation: %v %v deliveries=%d", work, err, deliveries)
	}
	retry, err := adapter.NextHeartbeatCapture(ctx, binding.Root, binding.Key())
	if err != nil || retry == nil || *retry != *capture {
		t.Fatalf("temporary preparation failure changed the sealed capture: %+v %v", retry, err)
	}
	if work, err := admitHeartbeatCapture(ctx, binding, func() error { return nil }, deliver); !work || err != nil || deliveries != 1 {
		t.Fatalf("failed eligible retry: %v %v deliveries=%d", work, err, deliveries)
	}
	pass()
	scheduled, err := mail.Claim(ctx, rt, "")
	if err != nil || scheduled == nil || scheduled.Message.Body != expected ||
		scheduled.Message.External == nil || scheduled.Message.External.HeartbeatDueAt != occurrence.DueAt {
		t.Fatalf("scheduled heartbeat claim: %+v %v", scheduled, err)
	}
	archive, err := os.ReadFile(scheduled.Path)
	if err != nil || bytes.Contains(archive, []byte(stderrMarker)) || bytes.Contains(archive, []byte(credentialMarker)) {
		t.Fatalf("native archive leaked a private failure marker: %v", err)
	}
	_, _, before := mail.Summary(ctx, rt, binding.Node)
	if before.InboundCount == nil || *before.InboundCount != 1 {
		t.Fatalf("unexpected scheduled inbound obligation: %+v", before)
	}
	report := "scheduled report with <angle brackets> & exact characters\n" + failure
	reply, err := mail.ReplyRemote(ctx, rt, binding, scheduled.Message.ID, report)
	if err != nil || len(reply.Replies) != 1 || reply.Replies[0].MessageID != scheduled.Message.ID {
		t.Fatalf("exact scheduled reply failed: %+v %v", reply, err)
	}
	_, _, after := mail.Summary(ctx, rt, binding.Node)
	if after.InboundCount == nil || *after.InboundCount != 0 {
		t.Fatalf("scheduled inbound obligation survived exact reply: %+v", after)
	}
	runs, err := os.ReadFile(filepath.Join(tmp, "collector-runs"))
	if err != nil || string(runs) != "started\n" {
		t.Fatalf("collector ran more than once: %q %v", runs, err)
	}
	pass()
	pass()
	want := []string{
		"<https://example.slack.com/archives/C1234/p1700000000000001|↩︎ 返信先>\n\nroot answer",
		"<https://example.slack.com/archives/C1234/p1700000000000002|↩︎ 返信先>\n\nchild answer",
		"heartbeat reply",
		"fresh owner message",
		report,
	}
	if strings.Join(posts, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("wrong synthetic webhook posts: %q", posts)
	}
}
