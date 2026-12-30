// Command validation owns isolated real-tmux fixtures. No code here is linked into PanePals.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type object = map[string]any
type env = map[string]string

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func require(ok bool, msg string, args ...any) {
	if !ok {
		panic(fmt.Errorf(msg, args...))
	}
}

func str(m object, k string) string { s, _ := m[k].(string); return s }
func sub(m object, k string) object { v, _ := m[k].(object); return v }
func list(m object, k string) []any { v, _ := m[k].([]any); return v }
func encoded(v any) string          { b, e := json.Marshal(v); check(e); return string(b) }
func decode(s string) object        { var m object; check(json.Unmarshal([]byte(s), &m)); return m }
func read(p string) string          { b, e := os.ReadFile(p); check(e); return string(b) }
func exists(p string) bool          { _, e := os.Stat(p); return e == nil }
func mkdir(p string)                { check(os.MkdirAll(p, 0700)) }
func write(p, s string) {
	mkdir(filepath.Dir(p))
	f, e := os.CreateTemp(filepath.Dir(p), ".write-*")
	check(e)
	_, e = f.WriteString(s)
	check(e)
	check(f.Close())
	check(os.Rename(f.Name(), p))
}

func save(p string, v any) { write(p, encoded(v)+"\n") }
func appendJSON(p string, v any) {
	f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	check(e)
	check(json.NewEncoder(f).Encode(v))
	check(f.Close())
}

func glob(pattern string) []string { a, e := filepath.Glob(pattern); check(e); return a }
func abs(p string) string          { a, e := filepath.Abs(p); check(e); return a }
func nonce() string {
	var b [16]byte
	_, e := rand.Read(b[:])
	check(e)
	return hex.EncodeToString(b[:])
}

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func quote(s string) string  { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func shell(args ...string) string {
	out := make([]string, len(args))
	for i, v := range args {
		out[i] = quote(v)
	}
	return strings.Join(out, " ")
}

func executable() string { v, e := os.Executable(); check(e); return v }
func command(ctx context.Context, dir string, vars env, bin string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, bin, args...)
	c.Dir = dir
	c.Env = c.Environ()
	if vars["POSTMAN_SMOKE_EVIDENCE"] != "" {
		clean := c.Env[:0]
		for _, kv := range c.Env {
			key, _, _ := strings.Cut(kv, "=")
			if key != "TMUX" && key != "TMUX_PANE" && key != "CODEX_THREAD_ID" {
				clean = append(clean, kv)
			}
		}
		c.Env = clean
	}
	for k, v := range vars {
		c.Env = append(c.Env, k+"="+v)
	}
	return c
}

func run(dir string, vars env, input, bin string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := command(ctx, dir, vars, bin, args...)
	c.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	b, err := c.Output()
	require(err == nil, "%s %v: %v %s %s", bin, args, err, b, stderr.String())
	return string(b)
}

type fixture struct {
	root, home, work, state, socket, proof, bin string
	vars                                        env
}

func newFixture(bin string) *fixture {
	dir, e := os.MkdirTemp("/tmp", "pp-")
	check(e)
	dir, e = filepath.EvalSymlinks(dir)
	check(e)
	h := dir + "/home"
	f := &fixture{root: dir, home: h, work: h + "/work", state: dir + "/state/panepals", socket: dir + "/s", proof: dir + "/evidence", bin: abs(bin)}
	mkdir(f.work)
	mkdir(f.proof)
	mkdir(dir + "/bin")
	check(os.Symlink(f.bin, dir+"/bin/panepals"))
	f.vars = env{"HOME": h, "ZDOTDIR": h, "XDG_CONFIG_HOME": h + "/.config", "XDG_STATE_HOME": dir + "/state", "XDG_DATA_HOME": h + "/.local/share", "XDG_CACHE_HOME": h + "/.cache", "CODEX_HOME": h + "/.codex", "BASH_ENV": "", "ENV": "", "INPUTRC": h + "/.inputrc", "HISTFILE": h + "/.history", "TERM": "tmux-256color", "PATH": dir + "/bin:" + os.Getenv("PATH"), "POSTMAN_BIN": f.bin, "POSTMAN_SMOKE_EVIDENCE": f.proof, "POSTMAN_SMOKE_BIN_DIR": dir + "/bin"}
	return f
}

func (f *fixture) tmux(args ...string) string {
	return strings.TrimSpace(run(f.work, f.vars, "", "tmux", append([]string{"-S", f.socket, "-f", "/dev/null"}, args...)...))
}

func (f *fixture) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "tmux", "-S", f.socket, "kill-server").Run()
}

func (f *fixture) cli(pane, input string, args ...string) string {
	v := f.caller(pane)
	return run(f.work, v, input, f.bin, args...)
}

func (f *fixture) caller(pane string) env {
	v := env{}
	for k, s := range f.vars {
		v[k] = s
	}
	v["TMUX"] = f.socket + ",0,0"
	v["TMUX_PANE"] = pane
	return v
}

func workspaceFiles(state, pattern string) []string {
	var paths []string
	dirs, e := os.ReadDir(state)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	check(e)
	for _, d := range dirs {
		if d.IsDir() {
			paths = append(paths, glob(filepath.Join(state, d.Name(), pattern))...)
		}
	}
	return paths
}

func archive(path string) object {
	header, body, ok := strings.Cut(read(path), " -->\n\n")
	require(ok && strings.HasPrefix(header, "<!-- postman "), "invalid archive %s", path)
	m := decode(strings.TrimPrefix(header, "<!-- postman "))
	if c := sub(m, "context"); c != nil {
		size := int(c["bytes"].(float64))
		offset := size
		tag := ""
		require(size > 0 && size <= len(body) && str(c, "markdown") == "", "invalid context")
		switch c["version"] {
		case float64(1):
			require(c["body_offset"] == nil, "invalid v1 offset")
		case float64(2):
			offset = int(c["body_offset"].(float64))
			require(offset > 0 && offset <= size, "invalid offset")
			tag = fmt.Sprintln(offset)
		default:
			panic("invalid context version")
		}
		end := offset + len(body) - size
		ctx := body[:offset] + body[end:]
		require(digest(tag+ctx) == c["sha256"], "invalid context digest")
		body = body[offset:end]
		m["recipient_context"] = ctx
	} else if m["guidance_version"] == float64(1) {
		i := strings.LastIndex(body, "\n\n---\n<!-- postman reply guidance v1 -->\n")
		require(i >= 0 && strings.HasSuffix(body, "<!-- end postman reply guidance v1 -->\n"), "missing guidance")
		body = body[:i]
	}
	m["body"] = body
	return m
}

func sent(state, role, body, reply string) object {
	var match object
	for _, p := range workspaceFiles(state, "agents/"+role+"/sent/*.md") {
		m := archive(p)
		ok := body != "" && m["body"] == body
		if reply != "" {
			for _, r := range list(m, "replies") {
				if r.(object)["message_id"] == reply {
					ok = true
				}
			}
		}
		if ok {
			require(match == nil, "duplicate sent evidence")
			match = m
		}
	}
	require(match != nil, "missing sent evidence for %s", role)
	return match
}

// Propagate worker failures to the controller after waiting for all workers.
func parallel(n int, fn func(int)) {
	done := make(chan any, n)
	for i := range n {
		go func() { defer func() { done <- recover() }(); fn(i) }()
	}
	var first any
	for range n {
		if v := <-done; v != nil && first == nil {
			first = v
		}
	}
	if first != nil {
		panic(first)
	}
}
