package adapter

import (
	"testing"
	"time"
)

func TestHeartbeatCadenceEditsAndCoalescing(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var c HeartbeatCadence
	period := 15 * time.Minute
	if due := c.Due(now, 0, false); !due.IsZero() {
		t.Fatal("absent config scheduled a tick")
	}
	if due := c.Due(now, period, false); !due.IsZero() {
		t.Fatal("first valid config ran before the interval")
	}
	if due := c.Due(now.Add(period), period, true); !due.IsZero() {
		t.Fatal("started a second collector")
	}
	later := now.Add(4 * period)
	if due := c.Due(later, period, false); !due.Equal(now.Add(period)) {
		t.Fatalf("did not coalesce elapsed ticks: %v", due)
	}
	if due := c.Due(later, period, false); !due.IsZero() {
		t.Fatal("replayed an elapsed tick")
	}
	edited := later.Add(time.Minute)
	if due := c.Due(edited, time.Minute, false); !due.IsZero() {
		t.Fatal("interval edit ran immediately")
	}
	if due := c.Due(edited.Add(time.Minute), time.Minute, false); !due.Equal(edited.Add(time.Minute)) {
		t.Fatalf("edited cadence did not take effect: %v", due)
	}
	if due := c.Due(later.Add(time.Hour), 0, false); !due.IsZero() {
		t.Fatal("deletion left a due occurrence")
	}
}
