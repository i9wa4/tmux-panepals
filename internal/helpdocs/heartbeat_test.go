package helpdocs

import (
	"bytes"
	"os"
	"testing"
)

func TestEmbeddedHeartbeat(t *testing.T) {
	want, err := os.ReadFile("../../config/heartbeat.md")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Read("config", "heartbeat")
	if err != nil || len(got) == 0 || !bytes.Equal(got, want) {
		t.Fatalf("unexpected heartbeat output: %q, %v", got, err)
	}
}
