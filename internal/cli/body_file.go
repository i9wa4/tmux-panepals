package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/i9wa4/tmux-panepals/internal/config"
	"golang.org/x/sys/unix"
)

const maxBodyBytes = 60 * 1024

func readBodyFile(path string, allowedDirs []string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("--body-file requires an absolute path")
	}
	if allowedDirs == nil {
		allowedDirs = []string{"/tmp"}
		if tmp := os.Getenv("TMPDIR"); filepath.IsAbs(tmp) {
			allowedDirs = append(allowedDirs, tmp)
		}
	}
	dir, name := filepath.Split(path)
	if name == "" || name == "." || name == ".." {
		return "", errors.New("--body-file must name a regular file")
	}
	// Resolve the directory only. The final component must not be a symlink.
	parent, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("resolve --body-file directory: %w", err)
	}
	for _, allowed := range allowedDirs {
		resolved, err := filepath.EvalSymlinks(allowed)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(resolved, filepath.Join(parent, name))
		if err == nil && filepath.IsLocal(rel) && rel != "." {
			return readBodyFileInRoot(resolved, rel)
		}
	}
	return "", fmt.Errorf("--body-file must be inside an allowed directory: %s", strings.Join(allowedDirs, ", "))
}

func readBodyFileInRoot(dir, name string) (string, error) {
	before, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(before, opened) {
		return "", errors.New("--body-file allowed directory changed before it could be read")
	}
	info, err := root.Lstat(name)
	if err != nil {
		return "", fmt.Errorf("inspect --body-file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("--body-file must be a regular file, not a symlink")
	}
	parent, err := root.OpenFile(filepath.Dir(name), os.O_RDONLY|unix.O_DIRECTORY|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("open --body-file parent directory: %w", err)
	}
	defer func() { _ = parent.Close() }()
	file, err := openBodyFileAt(parent, filepath.Base(name))
	if err != nil {
		return "", fmt.Errorf("open --body-file: %w", err)
	}
	defer func() { _ = file.Close() }()
	current, err := file.Stat()
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(info, current) {
		return "", errors.New("--body-file changed before it could be read")
	}
	body, err := io.ReadAll(io.LimitReader(file, maxBodyBytes+1))
	if err != nil {
		return "", fmt.Errorf("read --body-file: %w", err)
	}
	if len(body) == 0 || len(body) > maxBodyBytes {
		return "", errors.New("--body-file must contain 1 to 61440 bytes")
	}
	if !utf8.Valid(body) {
		return "", errors.New("--body-file must be valid UTF-8")
	}
	return string(body), nil
}

// A native no-follow open pins the final component to this directory handle.
func openBodyFileAt(parent *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

type workspaceBody struct {
	text     string
	topology *config.WorkspaceTopology
}

func readWorkspaceBody(ctx context.Context, source config.Source, bodyFile string, fileInput bool) (workspaceBody, error) {
	if !fileInput {
		body, err := readHeredoc(os.Stdin)
		return workspaceBody{text: body}, err
	}
	if bodyFile == "" {
		return workspaceBody{}, errors.New("--body-file is required; this command does not read a body from stdin")
	}
	if !filepath.IsAbs(bodyFile) {
		return workspaceBody{}, errors.New("--body-file requires an absolute path")
	}
	topology, err := loadCommandTopology(ctx, source)
	if err != nil {
		return workspaceBody{}, err
	}
	body, err := readBodyFile(bodyFile, topology.BodyFileDirs)
	return workspaceBody{text: body, topology: &topology}, err
}

func (input workspaceBody) open(ctx context.Context, source config.Source) (workspaceCommand, error) {
	if input.topology == nil {
		return openWorkspaceCommand(ctx, source)
	}
	return bindWorkspaceCommand(ctx, source, os.Getenv("TMUX_PANE"), *input.topology)
}
