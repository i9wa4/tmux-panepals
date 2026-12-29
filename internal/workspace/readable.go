package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (s Store) directoryName(root string) (string, error) {
	home := s.Home
	if home == "" {
		home = string(filepath.Separator)
	}
	labelRoot := root
	if root == s.VisibleRoot && filepath.IsAbs(s.VisiblePath) {
		// A visible spelling is only a label candidate. The runtime has
		// already established its own canonical root independently.
		if verified, err := CanonicalRoot(s.VisiblePath, home); err == nil && verified == root {
			relative, err := filepath.Rel(home, s.VisiblePath)
			switch {
			case err == nil && relative == ".":
				labelRoot = "~"
			case err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)):
				labelRoot = "~/" + filepath.ToSlash(relative)
			}
		}
	}
	return DirectoryName(labelRoot, filepath.Clean(home))
}

// Callers that create state hold the existing canonical-root lock. Check
// saved identities before selecting a real directory or proposing a new one.
func (s Store) workspacePath(base *os.Root, root string) (string, error) {
	preferred, err := s.directoryName(root)
	if err != nil {
		return "", err
	}
	preferredInfo, err := base.Lstat(preferred)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	history, err := workspaceHistory(base, root)
	if err != nil {
		return "", err
	}
	entries, err := boundedEntries(base)
	if err != nil {
		return "", err
	}
	var existing string
	var existingInfo os.FileInfo
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() {
			continue
		}
		switch name {
		case "external", "locks", "registry", "%launch", "%status":
			continue
		}
		if strings.HasPrefix(name, ".new-") {
			info, err := base.Lstat(name)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return "", err
			}
			if !slices.ContainsFunc(history, func(old os.FileInfo) bool { return old != nil && os.SameFile(info, old) }) {
				continue
			}
		}
		record, info, err := readWorkspaceRecord(base, name)
		if err != nil {
			return "", err
		}
		for i, old := range history {
			if old != nil && os.SameFile(info, old) {
				history[i] = nil
			}
		}
		if record.Root != root {
			continue
		}
		if record.Version != workspaceRecordVersion {
			return "", migrationRequired(name)
		}
		if existing != "" {
			return "", fmt.Errorf("%w: multiple directories for canonical workspace %q", ErrUnknown, root)
		}
		existing, existingInfo = name, info
	}
	for _, old := range history {
		if old != nil {
			return "", ErrUnknown
		}
	}

	if preferredInfo != nil && (existingInfo == nil || !os.SameFile(preferredInfo, existingInfo)) {
		return "", errors.New("workspace original root mismatch or invalid identity record")
	}
	if existing != "" {
		return existing, nil
	}
	return preferred, nil
}

func readWorkspaceRecord(base *os.Root, name string) (workspaceRecord, os.FileInfo, error) {
	var record workspaceRecord
	dir, err := privateDir(base, name, false)
	if err != nil {
		return record, nil, err
	}
	defer func() { _ = dir.Close() }()
	if err := readJSON(dir, "workspace.json", &record); err != nil || record.Name != name ||
		record.Version != 1 && record.Version != workspaceRecordVersion {
		return record, nil, fmt.Errorf("%w: unreadable workspace identity at %q", ErrUnknown, name)
	}
	if _, err := Name(record.Root); err != nil {
		return record, nil, fmt.Errorf("%w: invalid workspace root at %q", ErrUnknown, name)
	}
	info, err := dir.Stat(".")
	return record, info, err
}

func migrationRequired(name string) error {
	return errors.New("existing workspace state requires offline directory migration: " + name)
}

// workspaceHistory records known pre-upgrade paths before discovery. Resolve
// them against actual directory entries by file identity, without following
// symlinks or treating a missing target as an empty mailbox.
func workspaceHistory(base *os.Root, root string) ([]os.FileInfo, error) {
	readable, err := Name(root)
	if err != nil {
		return nil, err
	}
	legacy, err := legacyName(root)
	if err != nil {
		return nil, err
	}
	oldPaths := []string{readable, legacy}
	if strings.Contains(legacy, "%2D") {
		oldPaths = append(oldPaths, shortenedName(strings.ReplaceAll(legacy, "%2D", "-"), legacy))
	}
	var history []os.FileInfo
	for _, old := range oldPaths {
		info, err := base.Lstat(old)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, migrationRequired(old)
		}
		history = append(history, info)
	}
	return history, nil
}

func shortenedName(pretty, name string) string {
	if len(pretty) > 200 {
		pretty = pretty[:200]
	}
	sum := sha256.Sum256([]byte(name))
	return pretty + "--" + hex.EncodeToString(sum[:16])
}
