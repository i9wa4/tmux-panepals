package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDevGenerateSessionNameProcess(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "p1376-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	home := filepath.Join(root, "home")
	alias := filepath.Join(home, "Alias_--")
	target := filepath.Join(home, "projects", "nested")
	escape := filepath.Join(home, "Escape")
	outside := filepath.Join(root, "OutsideAlias")
	for _, directory := range []string{target, filepath.Join(home, "projects", "repo"), filepath.Join(home, "repo")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, link := range [][2]string{{target, alias}, {root, escape}, {target, outside}} {
		if err := os.Symlink(link[0], link[1]); err != nil {
			t.Fatal(err)
		}
	}
	configHome, stateHome := filepath.Join(root, "config"), filepath.Join(root, "state")
	for _, tc := range []struct {
		name string
		cwd  string
		args []string
		want string
	}{
		{"alias cwd", alias, nil, "t--p--h--Alias%5F%2D%2D\n"},
		{"absolute alias", home, []string{alias}, "t--p--h--Alias%5F%2D%2D\n"},
		{"relative alias", home, []string{"Alias_--"}, "t--p--h--Alias%5F%2D%2D\n"},
		{"dot", alias, []string{"."}, "t--p--h--Alias%5F%2D%2D\n"},
		{"home", alias, []string{home}, "t--p--h\n"},
		{"divergent dot components", home, []string{"Alias_--/../repo"}, ""},
		{"canonical escape", home, []string{escape}, ""},
		{"lexical outside alias", home, []string{outside}, ""},
		{"missing", home, []string{"missing"}, ""},
		{"extra args", home, []string{".", "."}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, err := json.Marshal(append([]string{"dev", "generate-session-name"}, tc.args...))
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestIssue937PublicCLIChild$")
			cmd.Dir = tc.cwd
			cmd.Env = []string{
				"HOME=" + home, "PWD=" + tc.cwd, "PATH=/nonexistent",
				"XDG_CONFIG_HOME=" + configHome, "XDG_STATE_HOME=" + stateHome,
				"POSTMAN_TEST_PUBLIC_ARGS=" + string(args),
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			if tc.want == "" {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(stdout) != 0 || stderr.Len() == 0 {
					t.Fatalf("stdout = %q, stderr = %q, err = %v", stdout, stderr.String(), err)
				}
			} else if err != nil || string(stdout) != tc.want || stderr.Len() != 0 {
				t.Fatalf("stdout = %q, want %q, stderr = %q, err = %v", stdout, tc.want, stderr.String(), err)
			}
		})
	}
	for _, path := range []string{configHome, stateHome} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected config/state at %s: %v", path, err)
		}
	}
}
