package adapter

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestQueuePageStaysBounded(t *testing.T) {
	dir := t.TempDir()
	s := slackBridge{app: "A1234", channel: "C1234"}
	for i := 1024; i > 0; i-- {
		ts := fmt.Sprintf("1700000000_%06d", i)
		if err := os.WriteFile(filepath.Join(dir, "mention-A1234-C1234-"+ts+".md"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "slack-C1234-1700000000_000000-1700000000_000000.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	page, err := s.queuePage(t.Context(), dir)
	if err != nil || len(page) != QueueLimit || s.mentionTime(page[0]) != "1700000000.000001" || s.mentionTime(page[QueueLimit-1]) != "1700000000.000032" {
		t.Fatal(page, err)
	}
}
