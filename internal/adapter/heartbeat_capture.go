package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
)

const (
	heartbeatStreamLimit    = 4096
	heartbeatCommandTimeout = 5 * time.Second
)

func ownedHeartbeatInfo(info os.FileInfo) bool {
	if info == nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && (stat.Uid == 0 || stat.Uid == uint32(os.Geteuid()))
}

// A sticky, root-owned directory may contain a private child. It never
// qualifies as a PATH entry or working directory itself.
func trustedHeartbeatDirectory(info os.FileInfo, ancestor bool) bool {
	if !ownedHeartbeatInfo(info) || !info.IsDir() {
		return false
	}
	stat := info.Sys().(*syscall.Stat_t)
	return info.Mode().Perm()&0o022 == 0 ||
		(ancestor && stat.Uid == 0 && info.Mode()&os.ModeSticky != 0)
}

func trustedHeartbeatInfo(info os.FileInfo) bool {
	return ownedHeartbeatInfo(info) && info.Mode().Perm()&0o022 == 0
}

func trustedHeartbeatPath(path string, directory bool) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", errors.New("heartbeat path must be absolute and clean")
	}
	resolved, info, err := resolveHeartbeatPath(path, 0, false)
	if err != nil || (directory && !info.IsDir()) || (!directory && !info.Mode().IsRegular()) {
		return "", errors.New("unsafe heartbeat path")
	}
	return resolved, nil
}

func resolveHeartbeatPath(path string, links int, ancestor bool) (string, os.FileInfo, error) {
	if links >= 32 {
		return "", nil, errors.New("too many heartbeat symlinks")
	}
	if dir := filepath.Dir(path); dir != path {
		parent, info, err := resolveHeartbeatPath(dir, links, true)
		if err != nil || !info.IsDir() {
			return "", nil, errors.New("unsafe heartbeat parent directory")
		}
		path = filepath.Join(parent, filepath.Base(path))
	}
	info, err := os.Lstat(path)
	if err != nil || !ownedHeartbeatInfo(info) {
		return "", nil, errors.New("unsafe heartbeat path owner")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return "", nil, err
		}
		// Resolve each target component before interpreting any later
		// traversal. Managed links use clean absolute or relative targets.
		if filepath.Clean(target) != target {
			return "", nil, errors.New("unclean heartbeat link target")
		}
		if !filepath.IsAbs(target) {
			for _, part := range strings.Split(target, string(os.PathSeparator)) {
				if part == ".." {
					return "", nil, errors.New("heartbeat link target traverses a parent")
				}
			}
			target = filepath.Join(filepath.Dir(path), target)
		}
		return resolveHeartbeatPath(target, links+1, ancestor)
	}
	if (info.IsDir() && !trustedHeartbeatDirectory(info, ancestor)) ||
		(!info.IsDir() && (ancestor || !trustedHeartbeatInfo(info))) {
		return "", nil, errors.New("unsafe heartbeat path permissions")
	}
	return path, info, nil
}

// ReadHeartbeat reads one snapshot through the sole, already resolved
// configuration entry. Managed symlinks may resolve to a trusted regular file.
func ReadHeartbeat(path string) (config.Heartbeat, error) {
	if filepath.Base(path) != config.HeartbeatFilename {
		return config.Heartbeat{}, errors.New("invalid heartbeat configuration filename")
	}
	if _, err := os.Lstat(path); err != nil {
		return config.Heartbeat{}, err
	}
	if _, err := trustedHeartbeatPath(filepath.Dir(path), true); err != nil {
		return config.Heartbeat{}, errors.New("unsafe heartbeat configuration directory")
	}
	resolved, err := trustedHeartbeatPath(path, false)
	if err != nil {
		return config.Heartbeat{}, errors.New("cannot verify heartbeat configuration")
	}
	f, err := os.OpenFile(resolved, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return config.Heartbeat{}, errors.New("cannot open heartbeat configuration")
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !trustedHeartbeatInfo(info) || !info.Mode().IsRegular() ||
		info.Size() > config.MaxHeartbeatFile {
		return config.Heartbeat{}, errors.New("unsafe or oversized heartbeat configuration")
	}
	raw, err := io.ReadAll(io.LimitReader(f, config.MaxHeartbeatFile+1))
	if err != nil {
		return config.Heartbeat{}, errors.New("cannot read heartbeat configuration")
	}
	return config.ParseHeartbeat(raw)
}

type heartbeatCommand struct {
	name string
	path string
}

func heartbeatCommandPaths(path string) []string {
	var dirs []string
	for _, dir := range filepath.SplitList(path) {
		if resolved, err := trustedHeartbeatPath(dir, true); err == nil {
			dirs = append(dirs, resolved)
		}
	}
	return dirs
}

func findHeartbeatCommand(name string, dirs []string) (string, bool) {
	if filepath.Base(name) != name || name == "." || name == ".." {
		return "", false
	}
	for _, dir := range dirs {
		path, err := trustedHeartbeatPath(filepath.Join(dir, name), false)
		if err != nil {
			continue
		}
		info, err := os.Lstat(path)
		if err == nil && trustedHeartbeatInfo(info) && info.Mode().Perm()&0o111 != 0 {
			return path, true
		}
	}
	return "", false
}

// Native executables and scripts with a directly named trusted native
// interpreter are supported. An env shebang would perform another PATH lookup.
func verifiedHeartbeatExecutable(path string, allowScript bool) bool {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !trustedHeartbeatInfo(info) || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return false
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, current) {
		return false
	}
	var raw [256]byte
	n, err := f.Read(raw[:])
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	if !bytes.HasPrefix(raw[:n], []byte("#!")) {
		return true
	}
	// Accept the common kernel subset: an LF-terminated, argumentless
	// absolute path within the historical 128-byte shebang buffer.
	line, _, terminated := bytes.Cut(raw[2:n], []byte{'\n'})
	if !allowScript || !terminated || len(line) == 0 || len(line) > 125 || line[0] != '/' {
		return false
	}
	for _, c := range line {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '/' || c == '.' || c == '_' || c == '-' || c == '+' {
			continue
		}
		return false
	}
	name := string(line)
	if filepath.Base(name) == "env" {
		return false
	}
	interpreter, err := trustedHeartbeatPath(name, false)
	return err == nil && filepath.Base(interpreter) != "env" && verifiedHeartbeatExecutable(interpreter, false)
}

// CollectHeartbeat runs the fixed local list for one captured occurrence. It
// cannot admit mail or call an external provider.
func CollectHeartbeat(ctx context.Context, snapshot config.Heartbeat, directory string, diagnostic func(string)) (string, error) {
	return collectHeartbeat(ctx, snapshot, directory, heartbeatCommandTimeout, diagnostic)
}

func collectHeartbeat(ctx context.Context, snapshot config.Heartbeat, directory string, timeout time.Duration, diagnostic func(string)) (string, error) {
	if len(snapshot.Commands) == 0 {
		return snapshot.Body, nil
	}
	dirs := heartbeatCommandPaths(os.Getenv("PATH"))
	var commands []heartbeatCommand
	for _, name := range snapshot.Commands {
		if path, found := findHeartbeatCommand(name, dirs); found {
			commands = append(commands, heartbeatCommand{name, path})
		} else if diagnostic != nil {
			diagnostic("heartbeat executable unavailable: " + name)
		}
	}
	if len(commands) == 0 {
		return snapshot.Body, nil
	}
	workdir, err := trustedHeartbeatPath(directory, true)
	if err != nil {
		return "", errors.New("unsafe heartbeat working directory")
	}
	env := heartbeatEnvironment(dirs)
	var reserve int
	for _, command := range commands {
		reserve += len(command.name) + 128
	}
	body := snapshot.Body
	if !heartbeatResultFits(body, reserve) {
		return "", errors.New("heartbeat prompt has no room for bounded command results")
	}
	for _, command := range commands {
		head := "\n\n## " + command.name + "\n\n"
		reserve -= len(command.name) + 128
		output, failure := runHeartbeatCommand(ctx, command.path, workdir, env, timeout)
		if failure != "" {
			output = failure
			if diagnostic != nil {
				diagnostic("heartbeat executable " + command.name + ": " + failure)
			}
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if !heartbeatResultFits(body+head+output, reserve) {
			output = "Failed: output exceeds the heartbeat delivery budget."
		}
		body += head + output
	}
	return body, nil
}

// HeartbeatWorkerEnvironment excludes provider credentials and the sync route.
func HeartbeatWorkerEnvironment() []string {
	return heartbeatEnvironment(heartbeatCommandPaths(os.Getenv("PATH")))
}

func heartbeatEnvironment(dirs []string) []string {
	env := []string{"PATH=" + strings.Join(dirs, string(os.PathListSeparator))}
	for _, key := range []string{"HOME", "LANG", "LC_ALL", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	if value := os.Getenv("BACKLOG_CWD"); filepath.IsAbs(value) && !strings.ContainsAny(value, "\x00\r\n") {
		env = append(env, "BACKLOG_CWD="+value)
	}
	return env
}

func heartbeatResultFits(body string, reserve int) bool {
	if len(body)+reserve > config.MaxHeartbeatBody {
		return false
	}
	encoded, err := json.Marshal(body)
	return err == nil && len(encoded)+reserve <= 56*1024
}

type heartbeatStream struct {
	buffer   bytes.Buffer
	cancel   context.CancelFunc
	overflow *atomic.Bool
}

func (s *heartbeatStream) Write(p []byte) (int, error) {
	left := heartbeatStreamLimit - s.buffer.Len()
	if len(p) > left {
		_, _ = s.buffer.Write(p[:left])
		s.overflow.Store(true)
		s.cancel()
	} else {
		_, _ = s.buffer.Write(p)
	}
	return len(p), nil
}
