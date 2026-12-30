package adapter

import (
	"path/filepath"
	"testing"
)

func TestExclusiveSession(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "one")
	first, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Lock(dir); err == nil {
		_ = other.Close()
		t.Fatal("second adapter accepted")
	}
	second, err := Lock(filepath.Join(root, "two"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	_ = first.Close()
	next, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = next.Close()
}
