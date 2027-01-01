package adapter

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const (
	fixtureReportID = "m-20261228T150000.000000000Z-AbCd12"
	fixtureWebhook  = "https://hooks.slack.com/services/TestTeam/TestWebhook/FakeSecret"
)

type slackTransport func(*http.Request) (*http.Response, error)

func (f slackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSlackMentionRoutingUsesExactEvent(t *testing.T) {
	s := slackBridge{app: "A1234", team: "T1", channel: "C1234", self: "U1", botID: "B1", workspace: "https://example.slack.com"}
	root := `{ "type":"app_mention", "channel":"C1234", "user":"U2", "text":"<@U1> check ~~~~", "ts":"1700000001.000001" }`
	child := strings.TrimSuffix(root, " }") + `, "thread_ts":"1700000000.000000" }`
	wrap := func(event string) slackEnvelope {
		return slackEnvelope{Type: "events_api", Payload: json.RawMessage(`{"api_app_id":"A1234","team_id":"T1","event":` + event + `}`)}
	}
	for _, event := range []string{root, child} {
		name, body := s.request(wrap(event))
		if name != "mention-A1234-C1234-1700000001_000001.md" || string(body) != event ||
			!strings.HasSuffix(s.permalink(s.mentionTime(name)), "/archives/C1234/p1700000001000001") {
			t.Fatal(name, string(body))
		}
	}
	for _, event := range []string{
		strings.Replace(root, "C1234", "C2222", 1),
		strings.Replace(root, "app_mention", "message", 1),
		strings.Replace(root, "<@U1>", "<@U3>", 1),
		strings.Replace(root, "U2", "U1", 1),
		strings.Replace(root, "check", strings.Repeat("a", 33000), 1),
		strings.Replace(root, "check", strings.Repeat("<", 11000), 1),
		strings.Replace(root, "check", "\xff", 1),
		strings.Replace(root, `"channel"`, `"CHANNEL"`, 1),
		strings.Replace(root, `"ts"`, `"tſ"`, 1),
		strings.TrimSuffix(root, " }") + `, "tſ":"1700000002.000001"}`,
		strings.TrimSuffix(root, " }") + `, "text":"<@U1> ambiguous"}`,
		`{"text":`,
		`[]`,
	} {
		if name, _ := s.request(wrap(event)); name != "" {
			t.Fatal("accepted a foreign, self, oversized, malformed, ambiguous, or ordinary event")
		}
	}
}

func TestSlackPostsOneAdapterLinkToAddressedMention(t *testing.T) {
	for _, ts := range []string{"1700000000.000001", "1700000000.000002"} {
		t.Run(ts, func(t *testing.T) {
			f := newThreadedReportFixture(t)
			calls := 0
			s := slackBridge{app: "A1234", team: "T1", channel: "C1234", webhook: fixtureWebhook, workspace: "https://example.slack.com"}
			s.client = &http.Client{Transport: slackTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				var payload map[string]any
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if text, ok := payload["text"].(string); !ok ||
					text != "<https://example.slack.com/archives/C1234/p"+strings.ReplaceAll(ts, ".", "")+"|↩︎ 返信先>\n\n"+f.body ||
					strings.Count(text, "↩︎ 返信先") != 1 || len(payload) != 3 {
					t.Fatalf("wrong addressed mention payload: %v", payload)
				}
				return fixtureSlackResponse("ok")
			})}
			r := Report{ID: f.Report.ID, State: "reply", Body: f.body}
			for range 2 {
				if err := s.sendReport(t.Context(), f.root, r, s.mentionReplyText(ts, r.Body)); err != nil {
					t.Fatal(err)
				}
			}
			if calls != 1 {
				t.Fatalf("got %d posts", calls)
			}
		})
	}
}

func TestSlackWebhookReceiptAndRestart(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"success", "ok", 200},
		{"rate limit", "rate_limited", 429},
		{"lost response", "", 0},
		{"redirect", "", 307},
		{"server error", "ok", 500},
		{"nonplain receipt", `{"ok":true}`, 200},
		{"extra bytes", "ok" + strings.Repeat(" ", 65) + "bad", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newThreadedReportFixture(t)
			calls := 0
			err := f.send(t, func(r *http.Request) (*http.Response, error) {
				calls++
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if r.URL.String() != fixtureWebhook || r.Method != http.MethodPost ||
					len(payload) != 3 || payload["text"] != f.body ||
					payload["unfurl_links"] != false || payload["unfurl_media"] != false || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected webhook request")
				}
				expectFixtureFile(t, f.claim, f.digest())
				if tc.status == 0 {
					return nil, errors.New("client failure at " + fixtureWebhook)
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			if calls != 1 || (err == nil) != (tc.name == "success") || err != nil && strings.Contains(err.Error(), "FakeSecret") {
				t.Fatal("unexpected webhook result")
			}
			switch tc.name {
			case "success":
				expectFixtureFile(t, f.sent, f.body)
				expectNoFixtureFile(t, f.claim)
				expectNoFixtureFile(t, f.source)
			case "rate limit":
				expectNoFixtureFile(t, f.claim)
				expectFixtureFile(t, f.source, f.body)
			default:
				expectFixtureFile(t, f.claim, f.digest())
				rotated := fixtureWebhook + "Rotation"
				s := slackBridge{app: "A1234", team: "T1", channel: "C1234", webhook: rotated, client: &http.Client{Transport: f.unexpectedPost(t)}}
				if err := s.sendReport(t.Context(), f.root, f.Report, f.body); err != nil {
					t.Fatal(err)
				}
				expectFixtureFile(t, f.source, f.body)
				expectNoFixtureFile(t, f.sent)
			}
		})
	}
}

func TestSlackWebhookPinHoldsChangedTuple(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*slackBridge)
	}{
		{"missing URL", func(s *slackBridge) { s.webhook = "" }},
		{"noncanonical URL", func(s *slackBridge) { s.webhook += "?credential=FakeSecret" }},
		{"changed URL", func(s *slackBridge) { s.webhook += "Rotated" }},
		{"changed app", func(s *slackBridge) { s.app = "A9999" }},
		{"changed team", func(s *slackBridge) { s.team = "T2" }},
		{"changed channel", func(s *slackBridge) { s.channel = "C2222" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newThreadedReportFixture(t)
			if err := f.send(t, func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader("rate_limited"))}, nil
			}); !errors.Is(err, errWebhookNoPost) {
				t.Fatal("expected a pinned installation without successful delivery")
			}
			pinPath := filepath.Join(f.root, "binding.json")
			before, err := os.ReadFile(pinPath)
			if err != nil || !strings.Contains(string(before), `"slack_webhook"`) || strings.Contains(string(before), fixtureWebhook) {
				t.Fatal("expected only managed installation identity and digest")
			}
			s := slackBridge{app: "A1234", team: "T1", channel: "C1234", webhook: fixtureWebhook, client: &http.Client{Transport: f.unexpectedPost(t)}}
			tc.change(&s)
			err = s.sendReport(t.Context(), f.root, f.Report, f.body)
			if err == nil || strings.Contains(err.Error(), "FakeSecret") {
				t.Fatal("expected sanitized destination refusal")
			}
			expectFixtureFile(t, pinPath, string(before))
			expectNoFixtureFile(t, f.claim)
			expectNoFixtureFile(t, f.sent)
			expectFixtureFile(t, f.source, f.body)
		})
	}
}

func TestSlackWebhookPinFailurePrecedesClaim(t *testing.T) {
	f := newThreadedReportFixture(t)
	pinPath := filepath.Join(f.root, "binding.json")
	before, err := os.ReadFile(pinPath)
	if err != nil {
		t.Fatal(err)
	}
	var binding map[string]json.RawMessage
	if err := json.Unmarshal(before, &binding); err != nil {
		t.Fatal(err)
	}
	binding["slack_webhook"] = json.RawMessage("null")
	bad, err := json.Marshal(binding)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pinPath, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	s := slackBridge{app: "A1234", team: "T1", channel: "C1234", webhook: fixtureWebhook, client: &http.Client{Transport: f.unexpectedPost(t)}}
	if err := s.sendReport(t.Context(), f.root, f.Report, f.body); !errors.Is(err, errWebhookInstallation) {
		t.Fatal("expected existing invalid pin to hold")
	}
	expectFixtureFile(t, pinPath, string(bad))
	expectNoFixtureFile(t, f.claim)
	expectFixtureFile(t, f.source, f.body)
}

func TestSlackHoldsLegacyOutgoingReports(t *testing.T) {
	f := newThreadedReportFixture(t)
	s := slackBridge{app: "A1234", team: "T1", channel: "C1234", client: &http.Client{Transport: f.unexpectedPost(t)}}
	for _, report := range []Report{f.Report, {ID: f.Report.ID, State: "reply", SourceFile: "mention-A1234-C1234-1700000001_000001.md", Body: f.body}, {ID: f.Report.ID, State: "reply", SourceFile: "local-old.md", Body: f.body}} {
		if err := s.sendReports(t.Context(), f.root, []Report{report}); err != nil {
			t.Fatal(err)
		}
	}
	expectNoFixtureFile(t, f.claim)
	expectFixtureFile(t, f.source, f.body)
}

type reportFixture struct {
	root, source, claim, sent string
	Report                    Report
	body                      string
}

func newReportFixture(t *testing.T, r Report, body, destination string) reportFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"outbox", "sent"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFixtureFile(t, filepath.Join(root, ".lock"), "")
	binding, err := json.Marshal(map[string]string{"root": root, "destination": destination, "workspace": "~/repo", "session": "team", "node": "worker"})
	if err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(root, "binding.json"), string(binding))
	f := reportFixture{
		root: root, source: filepath.Join(root, "outbox", r.ID+".md"),
		claim: filepath.Join(root, "outbox", "."+r.ID+".claim"),
		sent:  filepath.Join(root, "sent", r.ID+".md"), Report: r, body: body,
	}
	writeFixtureFile(t, f.source, body)
	return f
}

func newThreadedReportFixture(t *testing.T) reportFixture {
	t.Helper()
	r := Report{ID: fixtureReportID, State: "message", Fresh: true, Body: "result"}
	return newReportFixture(t, r, r.Body, "T1-C1234")
}

func writeFixtureFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func expectFixtureFile(t *testing.T, path, text string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != text {
		t.Fatalf("%s: got %q, %v, want %q", filepath.Base(path), got, err, text)
	}
}

func expectNoFixtureFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s: expected absent, got %v", filepath.Base(path), err)
	}
}

func lockFixture(t *testing.T, root string) *os.File {
	t.Helper()
	lock, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		t.Fatal(err)
	}
	return lock
}

func closeFixtureLock(t *testing.T, lock *os.File) {
	t.Helper()
	if err := lock.Close(); err != nil {
		t.Error(err)
	}
}

func fixtureSlackResponse(text string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(text))}, nil
}

func (f reportFixture) digest() string { return fmt.Sprintf("%x\n", sha256.Sum256([]byte(f.body))) }

func (f reportFixture) send(t *testing.T, transport slackTransport) error {
	t.Helper()
	s := slackBridge{app: "A1234", team: "T1", channel: "C1234", webhook: fixtureWebhook, client: &http.Client{Transport: transport}}
	return s.sendReport(t.Context(), f.root, f.Report, f.body)
}

func (f reportFixture) unexpectedPost(t *testing.T) slackTransport {
	t.Helper()
	return func(*http.Request) (*http.Response, error) {
		t.Fatalf("%s must stay at the filesystem boundary", f.Report.ID)
		return nil, nil
	}
}

func TestSlackReportFailsClosedBeforePost(t *testing.T) {
	for _, tc := range []struct {
		name      string
		prepare   func(*testing.T, reportFixture)
		wantError bool
	}{
		{"previous process claim", func(t *testing.T, f reportFixture) { writeFixtureFile(t, f.claim, f.digest()) }, false},
		{"bad claim", func(t *testing.T, f reportFixture) { writeFixtureFile(t, f.claim, "bad\n") }, true},
		{"conflicting archive", func(t *testing.T, f reportFixture) { writeFixtureFile(t, f.sent, "different\n") }, true},
		{"same archive", func(t *testing.T, f reportFixture) { writeFixtureFile(t, f.sent, f.body) }, false},
		{"wrong binding", func(t *testing.T, f reportFixture) {
			writeFixtureFile(t, filepath.Join(f.root, "binding.json"), `{"destination":"T2-C1234"}`)
		}, true},
		{"held physical lock", func(t *testing.T, f reportFixture) {
			lock := lockFixture(t, f.root)
			t.Cleanup(func() { closeFixtureLock(t, lock) })
		}, true},
		{"legacy receipt", func(t *testing.T, f reportFixture) {
			writeFixtureFile(t, filepath.Join(f.root, ".slack-sent-"+f.Report.ID), "")
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newThreadedReportFixture(t)
			tc.prepare(t, f)
			if err := f.send(t, f.unexpectedPost(t)); (err != nil) != tc.wantError {
				t.Fatal(err)
			}
			expectFixtureFile(t, f.source, f.body)
		})
	}
}

func TestSlackReportKeepsNewClaimAfterIdenticalReplacement(t *testing.T) {
	for _, response := range []string{"ok", "ratelimited"} {
		t.Run(response, func(t *testing.T) {
			f := newThreadedReportFixture(t)
			err := f.send(t, func(_ *http.Request) (*http.Response, error) {
				lock := lockFixture(t, f.root)
				defer closeFixtureLock(t, lock)
				expectFixtureFile(t, f.claim, f.digest())
				if err := os.Remove(f.claim); err != nil {
					t.Fatal(err)
				}
				writeFixtureFile(t, f.claim, f.digest())
				if response == "ratelimited" {
					return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(response))}, nil
				}
				return fixtureSlackResponse(response)
			})
			if err == nil || !strings.Contains(err.Error(), "claim owner changed") {
				t.Fatal(err)
			}
			expectFixtureFile(t, f.claim, f.digest())
			expectFixtureFile(t, f.source, f.body)
			expectNoFixtureFile(t, f.sent)
		})
	}
}

func TestSlackRecoverCompletedReportClaim(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(*testing.T, reportFixture)
		wantError bool
		wantClaim bool
	}{
		{name: "matching residual"},
		{name: "wrong claim digest", change: func(t *testing.T, f reportFixture) {
			writeFixtureFile(t, f.claim, strings.Repeat("0", 64)+"\n")
		}, wantError: true, wantClaim: true},
		{name: "conflicting archive", change: func(t *testing.T, f reportFixture) {
			writeFixtureFile(t, f.sent, "unmatched bytes\n")
		}, wantError: true, wantClaim: true},
		{name: "same bytes also pending", change: func(t *testing.T, f reportFixture) {
			writeFixtureFile(t, f.source, f.body)
		}, wantClaim: true},
		{name: "different binding", change: func(t *testing.T, f reportFixture) {
			writeFixtureFile(t, filepath.Join(f.root, "binding.json"), `{"destination":"T2-C1234"}`)
		}, wantError: true, wantClaim: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newThreadedReportFixture(t)
			if err := os.Rename(f.source, f.sent); err != nil {
				t.Fatal(err)
			}
			writeFixtureFile(t, f.claim, f.digest())
			unrelated := filepath.Join(f.root, "outbox", ".other.claim")
			writeFixtureFile(t, unrelated, "preserve\n")
			if tc.change != nil {
				tc.change(t, f)
			}
			before, err := os.Stat(f.sent)
			if err != nil {
				t.Fatal(err)
			}
			sent, err := os.ReadFile(f.sent)
			if err != nil {
				t.Fatal(err)
			}
			digest, err := os.ReadFile(f.claim)
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := f.send(t, f.unexpectedPost(t)); (err != nil) != tc.wantError {
					t.Fatal(err)
				}
			}
			after, err := os.Stat(f.sent)
			if err != nil || !os.SameFile(before, after) {
				t.Fatal("sent file changed in recovery", err)
			}
			expectFixtureFile(t, f.sent, string(sent))
			expectFixtureFile(t, unrelated, "preserve\n")
			if tc.wantClaim {
				expectFixtureFile(t, f.claim, string(digest))
			} else {
				expectNoFixtureFile(t, f.source)
				expectNoFixtureFile(t, f.claim)
				entries, err := os.ReadDir(filepath.Dir(f.sent))
				if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(f.sent) {
					t.Fatal(entries, err)
				}
			}
		})
	}
}

func TestSlackWebhookPinCannotBeWrittenBeforeClaim(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unprivileged filesystem permissions")
	}
	f := newThreadedReportFixture(t)
	pinPath := filepath.Join(f.root, "binding.json")
	before, err := os.ReadFile(pinPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.root, 0o700) })
	s := slackBridge{app: "A1234", team: "T1", channel: "C1234", webhook: fixtureWebhook, client: &http.Client{Transport: f.unexpectedPost(t)}}
	if err := s.sendReport(t.Context(), f.root, f.Report, f.body); !errors.Is(err, errWebhookInstallation) {
		t.Fatal("expected first pin write failure to hold the report")
	}
	expectFixtureFile(t, pinPath, string(before))
	expectNoFixtureFile(t, f.claim)
	expectFixtureFile(t, f.source, f.body)
}
