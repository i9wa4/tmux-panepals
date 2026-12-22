package cli

import (
	"path/filepath"
	"testing"
)

func TestAdapterBindingLifetime(t *testing.T) {
	dir := externalDirectory(filepath.Join(t.TempDir(), "panepals"))
	lock, err := lockAdapter(dir, "session", "route1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := activeAdapter(dir, "session"); err != nil || got != "route1" {
		t.Fatal(got, err)
	}
	if _, err := activeAdapter(dir, "other"); err == nil {
		t.Fatal("wrong session")
	}
	if other, err := lockAdapter(dir, "session", "route2"); err == nil {
		_ = other.Close()
		t.Fatal("duplicate listener")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := activeAdapter(dir, "session"); err != nil || got != "" {
		t.Fatal(got, err)
	}
}
