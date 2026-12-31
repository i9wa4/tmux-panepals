package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newHeartbeatFixtureRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "mailbox")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHeartbeatCaptureRecoversExactBytesWithoutBlockingLaterOccurrences(t *testing.T) {
	root := newHeartbeatFixtureRoot(t)
	binding := strings.Repeat("1", 64)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	uncertain, partial, err := BeginHeartbeatOccurrence(root, binding, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = partial.WriteString(`{"occurrence":`)
	if err != nil {
		t.Fatal(err)
	}
	if err := partial.Close(); err != nil {
		t.Fatal(err)
	}
	want, file, err := BeginHeartbeatOccurrence(root, binding, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	const body = "prompt\n\n## System load\n\nexact collected bytes\n"
	if err := SealHeartbeatCapture(file, want, body); err != nil {
		t.Fatal(err)
	}
	if err := SealHeartbeatCapture(file, want, "replacement"); err == nil {
		t.Fatal("replaced a sealed capture")
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := NextHeartbeatCapture(t.Context(), root, binding)
	if err != nil || got == nil || got.Occurrence != want || got.Body != body {
		t.Fatalf("reopened capture: %+v %v", got, err)
	}
	if wrong, err := NextHeartbeatCapture(t.Context(), root, strings.Repeat("2", 64)); err != nil || wrong != nil {
		t.Fatalf("wrong binding acquired capture: %+v %v", wrong, err)
	}
	if err := FinishHeartbeatCapture(root, *got, HeartbeatAdmitted); err != nil {
		t.Fatal(err)
	}
	if next, err := NextHeartbeatCapture(t.Context(), root, binding); err != nil || next != nil {
		t.Fatalf("replayed an admitted capture: %+v %v", next, err)
	}
	path := filepath.Join(root, ".heartbeat", "terminal", uncertain.ID, "capture")
	if raw, err := os.ReadFile(path); err != nil || !strings.HasSuffix(string(raw), `{"occurrence":`) {
		t.Fatalf("uncertain capture was changed: %q %v", raw, err)
	}
}

func TestHeartbeatFailedAdmissionHoldsExactCaptureAndContinues(t *testing.T) {
	root := newHeartbeatFixtureRoot(t)
	binding := strings.Repeat("a", 64)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 2 {
		o, file, err := BeginHeartbeatOccurrence(root, binding, now.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		if err := SealHeartbeatCapture(file, o, "captured prompt"); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	first, err := NextHeartbeatCapture(t.Context(), root, binding)
	if err != nil || first == nil {
		t.Fatalf("first capture: %+v %v", first, err)
	}
	if err := FinishHeartbeatCapture(root, *first, HeartbeatHeld); err != nil {
		t.Fatal(err)
	}
	second, err := NextHeartbeatCapture(t.Context(), root, binding)
	if err != nil || second == nil || second.Occurrence.ID == first.Occurrence.ID {
		t.Fatalf("held capture blocked later work: %+v %v", second, err)
	}
	for _, suffix := range []string{"capture", "held"} {
		if _, err := os.Stat(filepath.Join(root, ".heartbeat", "terminal", first.Occurrence.ID, suffix)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHeartbeatRecoversTerminalMarkerBeforeRemovingCapture(t *testing.T) {
	for _, disposition := range []HeartbeatDisposition{HeartbeatAdmitted, HeartbeatArchiveTooLarge} {
		t.Run(string(disposition), func(t *testing.T) {
			root := newHeartbeatFixtureRoot(t)
			binding := strings.Repeat("d", 64)
			o, file, err := BeginHeartbeatOccurrence(root, binding, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			sealErr := SealHeartbeatCapture(file, o, "durable capture")
			if err := file.Close(); sealErr != nil || err != nil {
				t.Fatalf("seal fixture capture: %v %v", sealErr, err)
			}
			active := filepath.Join(root, ".heartbeat", "active", o.ID)
			entry, err := os.OpenRoot(active)
			if err != nil {
				t.Fatal(err)
			}
			err = writeHeartbeatRecord(entry, string(disposition), o)
			_ = entry.Close()
			if err != nil {
				t.Fatal(err)
			}
			if next, err := NextHeartbeatCapture(t.Context(), root, binding); err != nil || next != nil {
				t.Fatalf("terminal capture replayed after restart: %+v %v", next, err)
			}
			terminal := filepath.Join(root, ".heartbeat", "terminal", o.ID)
			if _, err := os.Stat(filepath.Join(terminal, string(disposition))); err != nil {
				t.Fatalf("missing terminal custody: %v", err)
			}
			if _, err := os.Stat(active); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("terminal occurrence remained active: %v", err)
			}
			raw, err := os.ReadFile(filepath.Join(terminal, "capture"))
			if disposition == HeartbeatAdmitted {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("admitted capture was not retired: %v", err)
				}
			} else if err != nil || !strings.Contains(string(raw), "durable capture") {
				t.Fatalf("overflow recovery discarded the sealed capture: %v", err)
			}
		})
	}
}
