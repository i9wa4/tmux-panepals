package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAdapterRootKeepsOriginalSessionAndSeparatesNewOnes(t *testing.T) {
	state := t.TempDir()
	old := filepath.Join(state, "external")
	if err := os.Mkdir(old, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(ExternalBinding{Session: "home", Root: old})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "binding.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AdapterRoot(state, "home"); got != old {
		t.Fatalf("lost original binding at %s", got)
	}
	work := AdapterRoot(state, "work")
	if work == old || work == AdapterRoot(state, "oss") || work != AdapterRoot(state, "work") {
		t.Fatalf("unexpected session mapping %s", work)
	}
}
