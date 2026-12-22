package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

var slackDestination = regexp.MustCompile(`^T[A-Z0-9]+-[CG][A-Z0-9]{3,24}$`)

// The same interface can sync another channel later. Keep archived requests,
// queued messages and delivery receipts tied to the original destination.
func slackDirectory(stateRoot string, b workspace.ExternalBinding) string {
	b.Root = ""
	return filepath.Join(filepath.Dir(stateRoot), "panepals-slack-sync", b.Key())
}

func slackBinding(stateRoot string, b workspace.ExternalBinding, destination string) (workspace.ExternalBinding, error) {
	if !slackDestination.MatchString(destination) {
		return b, errors.New("invalid Slack team/channel")
	}
	b.GitHub = false
	b.Slack = destination
	b.Root = filepath.Join(slackDirectory(stateRoot, b), destination)
	return b, nil
}

// Only the listener needs Slack credentials. A process lock makes its route
// expire on exit, including SIGKILL. Never infer a live route from old files.
func lockSlack(dir, identity, destination string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "listener"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, errors.New("cannot lock Slack listener for this interface")
	}
	if err = f.Truncate(0); err == nil {
		_, err = f.WriteString(identity + "\n" + destination)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func activeSlack(dir, identity string) (string, error) {
	f, err := os.OpenFile(filepath.Join(dir, "listener"), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err == nil {
		return "", nil
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return "", err
	}
	prefix := identity + "\n"
	if len(data) <= len(prefix) || string(data[:len(prefix)]) != prefix || !slackDestination.Match(data[len(prefix):]) {
		return "", errors.New("active Slack listener does not match this session")
	}
	return string(data[len(prefix):]), nil
}
