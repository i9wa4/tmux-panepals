package config

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHeartbeatParsesExactBodyAndOptionalCommands(t *testing.T) {
	const body = "現在の作業状況を報告してください。\n"
	for _, tc := range []struct {
		fields string
		want   []string
	}{
		{"", nil},
		{"commands: []\n", nil},
		{"commands:\n  - system-load\n  - backlog-status\n", []string{"system-load", "backlog-status"}},
	} {
		source := "---\ninterval: 15m\n" + tc.fields + "---\n\n" + body
		got, err := ParseHeartbeat([]byte(source))
		if err != nil || got.Interval != 15*time.Minute || got.Body != body || !slices.Equal(got.Commands, tc.want) {
			t.Fatalf("unexpected heartbeat: %+v %v", got, err)
		}
	}
}

func TestHeartbeatRemovesOnlyOneSeparatorLine(t *testing.T) {
	const source = "---\r\ninterval: 15m\r\n---\r\n\r\n\r\nexact prompt\r\n"
	got, err := ParseHeartbeat([]byte(source))
	if err != nil || got.Body != "\r\nexact prompt\r\n" {
		t.Fatalf("stripped bytes %q: %v", got.Body, err)
	}
}

func TestHeartbeatRejectsUnsafeFrontmatter(t *testing.T) {
	for _, fields := range []string{
		"", "interval: 0s", "interval: -5m", "interval: nope", "interval: 15",
		"interval: 15m\ninterval: 5m",
		"interval: 15m\ncommands: null",
		"interval: 15m\ncommands: [../collector]",
		"interval: 15m\ncommands: ['cat; echo']",
		"interval: 15m\ncommands: [&literal tool, *literal]",
		"interval: 15m\ncommand: tool",
		"interval: 15m\ncommands: [" + strings.Repeat("cmd,", 8) + "cmd]",
	} {
		source := fmt.Sprintf("---\n%s\n---\nbody\n", fields)
		if _, err := ParseHeartbeat([]byte(source)); err == nil {
			t.Fatalf("accepted invalid heartbeat: %q", fields)
		}
	}
	if _, err := ParseHeartbeat([]byte("---\ninterval: 15m\n---\n" + strings.Repeat("x", MaxHeartbeatBody+1))); err == nil {
		t.Fatal("accepted oversized prompt")
	}
}
