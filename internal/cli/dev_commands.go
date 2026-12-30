package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func runDev(args []string) error {
	if len(args) == 0 || args[0] != "generate-session-name" || len(args) > 2 {
		return errors.New("usage: panepals dev generate-session-name [path]")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	home = filepath.Clean(home)

	var path string
	if len(args) == 2 {
		path = args[1]
		if path == "" {
			return errors.New("path must not be empty")
		}
	}
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		if path == "" {
			path = cwd
		} else {
			// Preserve dot components until symlink resolution checks the target.
			path = cwd + string(filepath.Separator) + path
		}
	}

	canonical, err := workspace.CanonicalRoot(path, home)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(home, path)
	if err != nil {
		return err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("path is outside lexical HOME")
	}

	normalized, err := workspace.CanonicalRoot(filepath.Join(home, relative), home)
	if err != nil {
		return err
	}
	if normalized != canonical {
		return errors.New("lexical path resolves to a different workspace root")
	}

	label := "~"
	if relative != "." {
		label += "/" + filepath.ToSlash(relative)
	}
	name, err := workspace.DirectoryName(label, home)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, name)
	return err
}
