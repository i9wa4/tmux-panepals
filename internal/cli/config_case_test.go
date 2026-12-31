package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAutomaticTeamConfigFilenameCase(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	dir := filepath.Join(base, "panepals")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const body = "## `edges`\n```mermaid\ngraph LR\nworker --- peer\n```\n## `worker`\nWorker\n## `peer`\nPeer\n"
	lower, upper := filepath.Join(dir, "panepals.md"), filepath.Join(dir, "PANEPALS.md")
	if err := os.WriteFile(lower, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(upper); errors.Is(err, os.ErrNotExist) {
		source, err := newWorkspaceFlags("case").source(nil)
		if err != nil || source.Path != upper || !source.Builtin {
			t.Fatalf("lowercase-only file changed the automatic source: %+v %v", source, err)
		}
	} else {
		t.Log("case-insensitive filesystem aliases the two filenames")
	}
	if err := os.Remove(lower); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upper, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	source, err := newWorkspaceFlags("case").source(nil)
	if err != nil || source.Path != upper || source.Builtin {
		t.Fatalf("uppercase team config was not selected: %+v %v", source, err)
	}
	if _, err := source.Load(t.Context()); err != nil {
		t.Fatalf("uppercase team configuration did not load: %v", err)
	}
}
