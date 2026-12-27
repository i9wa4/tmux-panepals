package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"syscall"
)

// Old absolute archive paths must keep working. Reuse a verified legacy
// directory in place and expose the new spelling as a relative symlink.
// Read-only callers perform the same lookup without creating anything.
func storageName(base *os.Root, root, name string) (string, error) {
	old, err := legacyName(root)
	if err != nil || old == name {
		return name, err
	}
	ws, err := privateDir(base, old, false)
	if errors.Is(err, os.ErrNotExist) {
		// A dangling pre-upgrade alias is evidence of missing history.
		_, err = checkReadableAlias(base, old, legacyAlias(old))
		return name, err
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = ws.Close() }()
	var id workspaceRecord
	if readJSON(ws, "workspace.json", &id) != nil {
		return "", ErrUnknown
	}
	if id != (workspaceRecord{1, root, old}) {
		// A new single-component "a-b" can occupy the old key for "a/b".
		if other, err := Name(id.Root); err == nil && other == old && id == (workspaceRecord{1, id.Root, old}) {
			return name, nil
		}
		return "", ErrUnknown
	}
	_, err = checkReadableAlias(base, old, name)
	return old, err
}

func legacyAlias(name string) string {
	if !strings.Contains(name, "%2D") {
		return name
	}
	return shortenedName(strings.ReplaceAll(name, "%2D", "-"), name)
}

func shortenedName(pretty, name string) string {
	if len(pretty) > 200 {
		pretty = pretty[:200]
	}
	sum := sha256.Sum256([]byte(name))
	return pretty + "--" + hex.EncodeToString(sum[:16])
}

// checkReadableAlias never follows the alias. A known alias without its real
// target indicates missing history, not permission to initialize a new mailbox.
func checkReadableAlias(base *os.Root, name, alias string) (bool, error) {
	if alias == name {
		return true, nil
	}
	info, err := base.Lstat(alias)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	target, linkErr := base.Readlink(alias)
	if info.Mode()&os.ModeSymlink == 0 || !ok || stat.Uid != uint32(os.Geteuid()) || linkErr != nil || target != name {
		return false, errors.New("unsafe readable workspace alias: " + alias)
	}
	real, err := base.Lstat(name)
	if err != nil || !privateInfo(real, true) {
		return false, errors.New("readable workspace alias has missing or unsafe history: " + alias)
	}
	return true, nil
}

// Called under the existing workspace lock after the real identity is verified.
// Atomic publication is resumable: an interruption leaves either no alias or
// this exact link; it never moves history or hands off a lock.
func ensureReadableAlias(base *os.Root, name, alias string) error {
	exists, err := checkReadableAlias(base, name, alias)
	if err != nil || exists {
		return err
	}
	if err := base.Symlink(name, alias); err != nil {
		if errors.Is(err, os.ErrExist) {
			exists, checkErr := checkReadableAlias(base, name, alias)
			if checkErr != nil {
				return checkErr
			}
			if !exists {
				return ErrUnknown
			}
			return syncDirectory(base)
		}
		return err
	}
	return syncDirectory(base)
}
