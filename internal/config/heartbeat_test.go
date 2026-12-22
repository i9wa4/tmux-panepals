package config

import "testing"

func TestHeartbeatBody(t *testing.T) {
	for _, raw := range []string{"heartbeat:\n  body: hello", "daemon:\n  defaults:\n    heartbeat:\n      body: hello"} {
		got, err := parseHeartbeatDefaults("---\n" + raw + "\n---\n")
		if err != nil || got != "hello" {
			t.Fatal(got, err)
		}
	}
	if _, err := parseHeartbeatDefaults("---\nheartbeat: {}\n---\n"); err == nil {
		t.Fatal("accepted empty heartbeat")
	}
}
