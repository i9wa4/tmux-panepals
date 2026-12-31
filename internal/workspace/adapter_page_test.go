package workspace

import (
	"testing"
	"time"
)

func TestAdapterReportWindow(t *testing.T) {
	var batch ExternalSync
	for i := 10000; i > 0; i-- {
		batch.keepReport(ExternalReport{CreatedAt: time.Unix(int64(i), 0)})
		if len(batch.Reports) > 16 {
			t.Fatal("unbounded report window")
		}
	}
	if len(batch.Reports) != 16 {
		t.Fatal(len(batch.Reports))
	}
	for i, r := range batch.Reports {
		if r.CreatedAt.Unix() != int64(i+1) {
			t.Fatal(r)
		}
	}
}

func TestAdapterRoundTrip(t *testing.T) {
	ctx := t.Context()
	m, rt, b := externalFixture(t)
	b.Root += "-adapter"
	b.Destination = "T1-C1234"
	route := func(report ExternalReport) bool { return report.SourceFile == "event.md" }
	if _, err := m.DeliverExternalInput(ctx, rt, b, "event.md", []byte("question")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SyncAdapter(ctx, rt, b, route); err != nil {
		t.Fatal(err)
	}
	msg := claimExternal(t, m, rt).Message
	if _, err := m.ReplyRemote(ctx, rt, b, msg.ID, "answer"); err != nil {
		t.Fatal(err)
	}
	got, err := m.SyncAdapter(ctx, rt, b, route)
	if err != nil || len(got.Reports) != 1 || got.Reports[0].Body != "answer" || got.Reports[0].SourceFile != "event.md" {
		t.Fatal(got, err)
	}
}
