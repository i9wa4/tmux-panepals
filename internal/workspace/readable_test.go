package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestReadableNamesMatchSessionComponents(t *testing.T) {
	for root, want := range map[string]string{
		"~/path/to/dir":                "path--to--dir",
		"~/a/b-c":                      "a--b-c",
		"~/a-b/c":                      "a-b--c",
		"~/ghq/github.com/PIVOT-media": "ghq--github_com--PIVOT-media",
		"~/ghq/github.com/i9wa4/dotfiles/.worktrees/issue-500-test": "ghq--github_com--i9wa4--dotfiles--_worktrees--issue-500-test",
		"~/a_b/%/-a-/a--b": "a%5Fb--%25--%2Da%2D--a%2D%2Db",
		"~/A/a":            "A--a",
		"~/チ":              "%E3%83%81",
		"~/LOCKS":          "%4COCKS",
	} {
		if got, err := Name(root); err != nil || got != want {
			t.Errorf("%s: got %q, want %q (%v)", root, got, want, err)
		}
	}
	pretty, err := Name("~/" + strings.Repeat("long-", 80))
	if err != nil || len(pretty) > 234 {
		t.Fatalf("unbounded display name %q: %v", pretty, err)
	}
}

func TestWorkspaceDirectoryInterruptedAndConcurrentPublication(t *testing.T) {
	store := Store{StateRoot: t.TempDir()}
	failed := errors.New("interrupted publication")
	store.beforePublish = func() error { return failed }
	runtime := func() *storedRuntime {
		rt := storageRuntime()
		rt.snapshot.Root = "~/work/team-a"
		return rt
	}
	if err := store.WithVerified(context.Background(), runtime(), noMutation); !errors.Is(err, failed) {
		t.Fatal(err)
	}
	pretty, _ := Name(runtime().snapshot.Root)
	if _, err := os.Lstat(filepath.Join(store.StateRoot, pretty)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published workspace despite interrupted creation", err)
	}
	store.beforePublish = nil
	var ready sync.WaitGroup
	ready.Add(8)
	start := make(chan struct{})
	results := make(chan error, 8)
	for range 8 {
		go func() {
			ready.Done()
			<-start
			results <- store.WithVerified(context.Background(), runtime(), noMutation)
		}()
	}
	ready.Wait()
	close(start)
	succeeded := 0
	for range 8 {
		if err := <-results; err == nil {
			succeeded++
		} else if !errors.Is(err, ErrBusy) {
			t.Fatal(err)
		}
	}
	if succeeded == 0 {
		t.Fatal("no publisher admitted")
	}
	entries, err := os.ReadDir(store.StateRoot)
	if err != nil || len(entries) != 2 {
		t.Fatalf("duplicate or interrupted workspace remains: %v %v", entries, err)
	}
	info, err := os.Lstat(filepath.Join(store.StateRoot, pretty))
	if err != nil || !info.IsDir() {
		t.Fatalf("new workspace must be a real directory: %v %v", info, err)
	}
}

func TestReadableOverlappingKeysStaySeparate(t *testing.T) {
	store := Store{StateRoot: t.TempDir()}
	for _, root := range []string{"~/a-b", "~/a/b", "~/a-b", "~/a/b"} {
		rt := storageRuntime()
		rt.snapshot.Root = root
		if err := store.WithVerified(context.Background(), rt, func(ws *os.Root, _ Snapshot) error {
			return ws.WriteFile("marker", []byte(root), 0o600)
		}); err != nil {
			t.Fatal(root, err)
		}
	}
	for name, want := range map[string]string{"a-b": "~/a-b", "a--b": "~/a/b"} {
		got, err := os.ReadFile(filepath.Join(store.StateRoot, name, "marker"))
		if err != nil || string(got) != want {
			t.Fatal(name, string(got), err)
		}
	}
}
