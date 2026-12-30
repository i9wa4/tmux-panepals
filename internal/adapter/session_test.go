package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExclusiveSession(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "one")
	first, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Lock(dir); err == nil {
		_ = other.Close()
		t.Fatal("second adapter accepted")
	}
	second, err := Lock(filepath.Join(root, "two"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	_ = first.Close()
	next, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = next.Close()
}

func TestPersonalDurableBeforeAck(t *testing.T) {
	s := slackBridge{channel: "C1234", team: "T1", workspace: "https://example.slack.com"}
	dir := t.TempDir()
	var e slackEnvelope
	e.Type = "events_api"
	e.Payload.Team = s.team
	e.Payload.Event = slackMessage{Channel: "D1234", ChannelType: "im", Type: "message", User: "U1", TS: "1700000000.000001", Text: "private content"}
	for range 2 {
		if err := s.ingest(dir, e, []string{"<@U2"}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil || strings.Contains(string(raw), "private content") || !strings.Contains(string(raw), "/D1234/p1700000000000001") {
		t.Fatal(string(raw), err)
	}
}
