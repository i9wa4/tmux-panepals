package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Real terminal input drives every recipient action. No Codex, model server,
// API key, recipient registration, or Bash/Readline integration is involved.
func TestNotificationDrivenTerminalAgents(t *testing.T) {
	f := newRebuiltCLIFixture(t)
	validator := f.validator(t)

	// Twenty-four terminal cases plus six existing-config regressions share this
	// deadline. Native tmux/file operations vary on macOS; allow one minute
	// beyond the prior five-minute boundary while keeping the batch finite.
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, validator, "notification", "--postman", f.bin, "--agent", "fixture", "--case", "all", "--terminal", "both", "--timeout", "10", "--output", filepath.Join(f.dir, "notification-report.json"))
	cmd.Dir = repositorySource(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("terminal-driven notification matrix: %v\n%s", err, out)
	}
	t.Log("24 real-tmux cases passed in plain and bracketed editors")
	// Exercise a production-shaped, numbered panepals.md rather than replacing
	// the user's established template sections with an edges-only topology.
	for _, scenario := range []string{"rally", "approval", "rejected"} {
		t.Run("existing-config/"+scenario, func(t *testing.T) {
			cmd := exec.CommandContext(ctx, validator, "notification", "--postman", f.bin,
				"--case", scenario, "--terminal", "both", "--timeout", "10", "--postman-md",
				"internal/config/testdata/panepals-with-templates.md", "--output", filepath.Join(f.dir, scenario+"-existing-config.json"))
			cmd.Dir = repositorySource(t)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("existing configuration %s: %v\n%s", scenario, err, out)
			}
		})
	}
}

func (f *rebuiltCLIFixture) validator(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(f.dir, "validation")
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, "./scripts/validation")
	cmd.Dir = repositorySource(t)
	cmd.Env = f.buildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build validation tools: %v %s", err, out)
	}
	return bin
}
