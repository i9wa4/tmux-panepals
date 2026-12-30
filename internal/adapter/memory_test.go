package adapter

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestQueuePageAndReceiptsStayBounded(t *testing.T) {
	dir := t.TempDir()
	s := slackBridge{channel: "C1234"}
	h := history{Sent: map[string]bool{}}
	for i := 1024; i > 0; i-- {
		ts := fmt.Sprintf("1700000000_%06d", i)
		h.remember(ts)
		if err := os.WriteFile(filepath.Join(dir, "slack-C1234-"+ts+"-"+ts+".md"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if len(h.Sent) > 256 {
			t.Fatal("unbounded receipts")
		}
	}
	page, err := s.queuePage(t.Context(), dir)
	if err != nil || len(page) != queueLimit || s.postTime(page[0]) != "1700000000.000001" || s.postTime(page[queueLimit-1]) != "1700000000.000032" {
		t.Fatal(page, err)
	}
}
