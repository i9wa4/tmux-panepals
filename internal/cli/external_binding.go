package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

var validDestination = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)

func lockAdapter(dir, identity, destination string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	info, statErr := os.Stat(dir)
	if err != nil || resolved != dir || statErr != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return nil, errors.New("external directory must be a private real directory")
	}
	if _, err := os.Lstat(filepath.Join(dir, "workspace.json")); !os.IsNotExist(err) {
		return nil, errors.New("external conflicts with existing workspace state")
	}
	f, err := os.OpenFile(filepath.Join(dir, "listener"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, errors.New("cannot lock external listener for this interface")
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

func activeAdapter(dir, identity string) (string, error) {
	resolved, err := filepath.EvalSymlinks(dir)
	info, statErr := os.Stat(dir)
	if err != nil || resolved != dir || statErr != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return "", errors.New("external directory must be a private real directory")
	}
	if _, err := os.Lstat(filepath.Join(dir, "workspace.json")); !os.IsNotExist(err) {
		return "", errors.New("external conflicts with existing workspace state")
	}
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
	if len(data) <= len(prefix) || string(data[:len(prefix)]) != prefix || !validDestination.Match(data[len(prefix):]) {
		return "", errors.New("active external listener does not match this session")
	}
	return string(data[len(prefix):]), nil
}
