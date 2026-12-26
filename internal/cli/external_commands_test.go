package cli

import (
	"context"
	"testing"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func TestExternalIntakeContinuationNamesCurrentCommand(t *testing.T) {
	scans := 0
	result := Dispatch("external", []string{"local"}, Config{}, Handlers{
		External: func([]string) error {
			return intakeExternalBatches(context.Background(), func() (workspace.ExternalSync, error) {
				scans++
				return workspace.ExternalSync{More: true}, nil
			})
		},
	})
	if scans != 8 {
		t.Fatalf("external intake ran %d scans, want 8", scans)
	}
	const want = "channel intake still has more items; run panepals external again with the same destination and {} on stdin"
	if result.Err == nil || result.Err.Error() != want || result.Label != "panepals external" || result.ShowUsage {
		t.Fatalf("external continuation: %+v, want the normal CLI error with %q", result, want)
	}
	if _, overridesExit := result.Err.(interface{ ExitCode() int }); overridesExit {
		t.Fatal("external continuation overrode the ordinary error exit status")
	}
}
