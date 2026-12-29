package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadBodyFile(t *testing.T) {
	parent := t.TempDir()
	allowed := filepath.Join(parent, "allowed")
	outside := filepath.Join(parent, "home")
	for _, dir := range []string{allowed, outside} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(dir, name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	literal := "  first\r\n$HOME\n日本語\n"
	good := write(allowed, "body.md", literal)
	home := write(outside, "home.md", "outside")
	big := write(allowed, "big.md", strings.Repeat("x", maxBodyBytes+1))
	limit := strings.Repeat("a", maxBodyBytes)
	max := write(allowed, "max.md", limit)
	badUTF := write(allowed, "bad.md", "\xff")
	empty := write(allowed, "empty.md", "")
	alias := filepath.Join(parent, "alias")
	escape := filepath.Join(allowed, "escape")
	leaf := filepath.Join(allowed, "link.md")
	leafOutside := filepath.Join(allowed, "outside.md")
	for source, target := range map[string]string{alias: allowed, escape: outside, leaf: good, leafOutside: home} {
		if err := os.Symlink(target, source); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, file, want, refusal string }{
		{"literal", good, literal, ""},
		{"maximum", max, limit, ""},
		{"directory symlink", filepath.Join(alias, "body.md"), literal, ""},
		{"relative", "body.md", "", "absolute path"},
		{"directory", allowed + "/", "", "regular file"},
		{"missing", filepath.Join(allowed, "missing.md"), "", "inspect"},
		{"file symlink", leaf, "", "not a symlink"},
		{"file symlink outside", leafOutside, "", "not a symlink"},
		{"home", home, "", "allowed directory: " + allowed},
		{"parent traversal", allowed + "/../home/home.md", "", "allowed directory: " + allowed},
		{"directory symlink escape", filepath.Join(escape, "home.md"), "", "allowed directory: " + allowed},
		{"oversized", big, "", "61440"},
		{"invalid UTF-8", badUTF, "", "UTF-8"},
		{"empty", empty, "", "61440"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := readBodyFile(tc.file, []string{allowed})
			if tc.refusal == "" {
				if err != nil || body != tc.want {
					t.Fatalf("read %d bytes, want %d: %v", len(body), len(tc.want), err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Fatalf("read error %v, want %q", err, tc.refusal)
			}
		})
	}
	t.Setenv("TMPDIR", allowed)
	if body, err := readBodyFile(good, nil); err != nil || body != literal {
		t.Fatal(body, err)
	}
	original, err := os.ReadFile(good)
	if err != nil || string(original) != literal {
		t.Fatal("body file changed", err)
	}
}

func TestReadBodyFileDefaultTmp(t *testing.T) {
	file, err := os.CreateTemp("/tmp", "panepals-body-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(file.Name()) })
	if _, err := file.WriteString("default"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{file.Name(), resolved} {
		if body, err := readBodyFile(name, nil); err != nil || body != "default" {
			t.Fatal(name, body, err)
		}
	}
}

func TestOpenBodyFileAtRefusesTerminalSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plain.md"), []byte("literal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("plain.md", filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	parent, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = parent.Close() }()
	if got, err := openBodyFileAt(parent, "link.md"); err == nil {
		_ = got.Close()
		t.Fatal("native open followed a terminal symlink")
	}
	got, err := openBodyFileAt(parent, "plain.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := got.Close(); err != nil {
		t.Fatal(err)
	}
}
