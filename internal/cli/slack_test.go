package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestSlackRouting(t *testing.T) {
	s := slackBridge{team: "T1", channel: "C1234", self: "U1"}
	var e slackEnvelope
	if err := json.Unmarshal([]byte(`{"type":"events_api","payload":{"team_id":"T1","event":{"type":"message","channel":"C1234","user":"U2","text":"<@U1> check","ts":"1700000001.000001"}}}`), &e); err != nil {
		t.Fatal(err)
	}
	name, body := s.request(e)
	if s.thread(name) != e.Payload.Event.TS || !strings.HasSuffix(string(body), "check") {
		t.Fatal(name, string(body))
	}
	if retry, _ := s.request(e); retry != name {
		t.Fatal("unstable retry")
	}
	e.Payload.Event.Thread = "1700000000.000000"
	e.Payload.Event.Subtype = "bot_message"
	reply, _ := s.request(e)
	if s.thread(reply) != e.Payload.Event.Thread || reply == name {
		t.Fatal(reply)
	}
	for _, change := range []func(*slackEnvelope){
		func(x *slackEnvelope) { x.Payload.Team = "T2" },
		func(x *slackEnvelope) { x.Payload.Event.Channel = "C2222" },
		func(x *slackEnvelope) { x.Payload.Event.User = s.self },
		func(x *slackEnvelope) { x.Payload.Event.Text = "ambient" },
		func(x *slackEnvelope) { x.Payload.Event.Subtype = "message_changed" },
		func(x *slackEnvelope) { x.Payload.Event.TS = "../bad" },
	} {
		other := e
		change(&other)
		if got, _ := s.request(other); got != "" {
			t.Fatal(got)
		}
	}
}

type slackTransport func(*http.Request) (*http.Response, error)

func (f slackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSlackThreadedReportRetry(t *testing.T) {
	root := t.TempDir()
	calls := 0
	s := slackBridge{channel: "C1234", bot: "test"}
	s.client = &http.Client{Transport: slackTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var data map[string]any
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path != "/api/chat.postMessage" || data["channel"] != "C1234" || data["thread_ts"] != "1700000000.000000" || data["text"] != "[done] result" {
			t.Fatal(data)
		}
		result := `{"ok":true}`
		if calls == 1 {
			result = `{"ok":false,"error":"ratelimited"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})}
	reports := []workspace.ExternalReport{
		{ID: "foreign", SourceFile: "slack-C2222-1700000000_000000-1700000001_000001.md"},
		{ID: "report", SourceFile: "slack-C1234-1700000000_000000-1700000001_000001.md", State: "done", Body: "result"},
	}
	for i := range 3 {
		if err := s.sendReports(t.Context(), root, reports); (err != nil) != (i == 0) {
			t.Fatal(i, err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
