package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type skillStamp struct {
	Digest string
	At     time.Time
}
type skillHistory struct {
	Caller Binding
	Loaded map[string]skillStamp
}
type skillProgress struct {
	Caller Binding
	Done   map[string]string
}

// WithSkillClaim verifies the current recipient and receipt before opening
// private state. Never hold the workspace lock while writing a Skill to stdout.
func (m Mail) WithSkillClaim(ctx context.Context, rt Runtime, id string, fn func(*os.Root, Binding, Claimed) error) error {
	if !messageID(id) {
		return errors.New("invalid claimed message ID")
	}
	var state *os.Root
	var caller Binding
	var claim Claimed
	err := m.Store.WithVerified(ctx, rt, func(ws *os.Root, s Snapshot) error {
		caller = s.Caller
		read, err := openOwnBox(ws, caller.Role, "read")
		if err != nil {
			return err
		}
		defer func() { _ = read.Close() }()
		msg, err := readMessage(read, id+".md")
		if err != nil || msg.ID != id || msg.To != caller.Role {
			return errors.New("not this caller's claimed message")
		}
		var receipt ClaimReceipt
		if readJSON(read, id+".pop.json", &receipt) != nil || receipt.Version != 1 || receipt.ID != id || receipt.Role != caller.Role {
			return errors.New("missing matching POP receipt")
		}
		name, err := ReadableName(s.Root)
		if err != nil {
			return err
		}
		claim = Claimed{Message: msg, Path: filepath.Join(m.Store.StateRoot, name, "agents", caller.Role, "read", id+".md"), Receipt: receipt}
		root, err := privateDir(ws, "skill-loads", true)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		state, err = privateDir(root, caller.Role, true)
		return err
	})
	if state != nil {
		defer func() { _ = state.Close() }()
	}
	if err != nil {
		return err
	}
	return fn(state, caller, claim)
}

// AdvanceSkills previews the next required name with a nil writer. Otherwise
// emit exactly one package, recording progress only after a successful write.
func AdvanceSkills(dir *os.Root, caller Binding, id string, names []string, interval time.Duration, now time.Time, read func(string) ([]byte, error), out io.Writer) (string, error) {
	if !messageID(id) {
		return "", errors.New("invalid claim ID")
	}
	lock, err := dir.Open(".")
	if err != nil {
		return "", err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return "", err
	}
	var history skillHistory
	var progress skillProgress
	for file, v := range map[string]any{"recent.json": &history, id + ".json": &progress} {
		if err := readJSON(dir, file, v); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	if history.Caller != caller || history.Loaded == nil {
		history = skillHistory{caller, map[string]skillStamp{}}
	}
	if progress.Caller != caller || progress.Done == nil {
		progress = skillProgress{caller, map[string]string{}}
	}
	for name, stamp := range history.Loaded {
		if age := now.Sub(stamp.At); age < 0 || age >= interval {
			delete(history.Loaded, name)
		}
	}
	wrote := false
	for _, name := range names {
		data, err := read(name)
		if err != nil {
			return name, err
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		if progress.Done[name] == digest || history.Loaded[name].Digest == digest {
			continue
		}
		if out == nil || wrote {
			return name, nil
		}
		if _, err = fmt.Fprintf(out, "## Skill: %s\n\n%s\n\n", name, data); err != nil {
			return name, err
		}
		progress.Done[name] = digest
		if err = replaceJSON(dir, id+".json", progress); err != nil {
			return name, err
		}
		if interval > 0 {
			if len(history.Loaded) >= 256 {
				clear(history.Loaded)
			}
			history.Loaded[name] = skillStamp{digest, now}
			if err = replaceJSON(dir, "recent.json", history); err != nil {
				return name, err
			}
		}
		wrote = true
	}
	return "", nil
}
