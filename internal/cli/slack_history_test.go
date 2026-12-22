package cli

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSlackHistoryAfterStartup(t *testing.T) {
	s := slackBridge{team: "T1", channel: "C1234", self: "U1", bot: "secret", started: 1700000001000000}
	h := slackHistory{oldest: "1700000001.000000"}
	s.client = &http.Client{Transport: slackTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Path != "/api/conversations.history" || q.Get("oldest") != h.oldest || q.Get("channel") != s.channel || r.Header.Get("Authorization") != "Bearer secret" {
			t.Fatal("incorrect history request")
		}
		raw := `{"ok":true,"messages":[
 {"type":"message","user":"U1","ts":"1700000004.000000","text":"self"},
 {"type":"message","user":"U2","ts":"1700000003.000000","text":"second"}
 ],"has_more":true,"response_metadata":{"next_cursor":"next"}}`
		if q.Get("cursor") == "next" {
			raw = `{"ok":true,"messages":[
 {"type":"message","user":"U2","ts":"1700000002.000000","text":"first"},
 {"type":"message","user":"U2","ts":"1700000000.000000","text":"old"}
 ]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	var got []string
	fail := true
	deliver := func(name string, body []byte) (bool, error) {
		if name == "slack-C1234-1700000002_000000-1700000002_000000.md" && len(got) > 0 {
			return false, nil
		}
		if string(body) == "second" && fail {
			return false, errors.New("busy")
		}
		got = append(got, string(body))
		return true, nil
	}
	if n, err := s.poll(t.Context(), &h, deliver); err == nil || n != 1 || h.oldest != "1700000001.000000" {
		t.Fatal(n, err, h)
	}
	fail = false
	if n, err := s.poll(t.Context(), &h, deliver); err != nil || n != 1 || h.oldest != "1700000004.000000" || strings.Join(got, ",") != "first,second" {
		t.Fatal(n, err, h, got)
	}
	if n, err := s.poll(t.Context(), &h, deliver); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func TestSlackHistoryBackoff(t *testing.T) {
	calls := 0
	s := slackBridge{client: &http.Client{Transport: slackTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"90"}}, Body: http.NoBody}, nil
	})}}
	h := slackHistory{oldest: "1700000001.000000"}
	if _, err := s.poll(t.Context(), &h, nil); err == nil || time.Until(h.retryAt) < 80*time.Second {
		t.Fatal(err, h)
	}
	if _, err := s.poll(t.Context(), &h, nil); err != nil || calls != 1 {
		t.Fatal(calls, err)
	}
	for args, want := range map[string]time.Duration{"-- sync-slack": 5 * time.Second, "--every 10s -- sync-slack": 10 * time.Second} {
		opts, err := parseDaemonArgs(strings.Fields(args))
		if err != nil || opts.Every != want {
			t.Fatal(opts, err)
		}
	}
}
