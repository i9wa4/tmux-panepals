// Package workspace defines stable file-first workspace identity and ownership.
// These helpers validate supplied identities. A runtime adapter must verify
// native IDs and persist decisions under a lock before mailbox mutations.
package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/i9wa4/tmux-panepals/internal/binding"
)

var (
	ErrOwned   = errors.New("workspace has another live owner")
	ErrUnknown = errors.New("workspace owner liveness is unknown")
)

// CanonicalRoot resolves a verified native pane directory without consulting
// the CLI subprocess working directory. Only roots within canonical HOME are allowed.
func CanonicalRoot(root, home string) (string, error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(home) {
		return "", errors.New("workspace root and home must be absolute")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("workspace root is not a directory")
	}
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return "", fmt.Errorf("resolve home: %w", err)
	}
	rel, err := filepath.Rel(resolvedHome, resolved)
	if err == nil && rel == "." {
		return "~", nil
	}
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "~/" + filepath.ToSlash(rel), nil
	}
	return "", errors.New("workspace root is outside canonical home")
}

// Name follows the tmux session convention for HOME-relative paths.
func Name(root string) (string, error) {
	return encodeName(root, false)
}

// Existing locks, launch receipts and old mailbox paths use the original key.
func legacyName(root string) (string, error) {
	return encodeName(root, true)
}

// DirectoryName encodes a HOME-relative label under a lexical HOME.
func DirectoryName(root, home string) (string, error) {
	if !filepath.IsAbs(home) || filepath.Clean(home) != home || strings.ContainsRune(home, 0) {
		return "", errors.New("home is not canonical")
	}
	var initials []string
	if home != string(filepath.Separator) {
		for _, component := range strings.Split(strings.TrimPrefix(filepath.ToSlash(home), "/"), "/") {
			initial, size := utf8.DecodeRuneInString(component)
			if initial == utf8.RuneError && size == 1 {
				return "", errors.New("home component has an invalid UTF-8 initial")
			}
			initials = append(initials, encodeNameComponent(component[:size], false))
		}
	}
	return encodeNameWithPrefix(root, initials, false)
}

func encodeName(root string, legacy bool) (string, error) {
	return encodeNameWithPrefix(root, nil, legacy)
}

func encodeNameWithPrefix(root string, prefix []string, legacy bool) (string, error) {
	parts := prefix
	switch {
	case root == "~":
		if len(parts) == 0 {
			return "%00", nil
		}
	case strings.HasPrefix(root, "~/"):
		for _, part := range strings.Split(root[2:], "/") {
			if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
				return "", errors.New("root contains a noncanonical component")
			}
			parts = append(parts, encodeNameComponent(part, legacy))
		}
	default:
		return "", errors.New("root is not canonical")
	}
	separator := "--"
	if legacy {
		separator = "-"
	}
	name := strings.Join(parts, separator)
	switch strings.ToLower(name) {
	case "external", "registry", "locks":
		name = fmt.Sprintf("%%%02X%s", name[0], name[1:])
	}
	if len(name) > 250 {
		name = shortenedName(name, name)
	}
	return name, nil
}

func encodeNameComponent(part string, legacy bool) string {
	var encoded strings.Builder
	for j, b := range []byte(part) {
		switch {
		case b >= 'a' && b <= 'z', b >= '0' && b <= '9', legacy && (b == '_' || b == '.'):
			encoded.WriteByte(b)
		case !legacy && b >= 'A' && b <= 'Z':
			encoded.WriteByte(b)
		case !legacy && b == '.':
			encoded.WriteByte('_')
		case !legacy && b == '-' && j > 0 && j+1 < len(part) && part[j-1] != '-' && part[j+1] != '-':
			encoded.WriteByte('-')
		default:
			fmt.Fprintf(&encoded, "%%%02X", b)
		}
	}
	return encoded.String()
}

// Owner holds supplied server namespace/incarnation and native session/pane.
// Structural validity does not prove that this owner exists in tmux.
type Owner struct {
	Server      string `json:"server"`
	Incarnation string `json:"incarnation"`
	Session     string `json:"session"`
	Pane        string `json:"pane"`
}

func (o Owner) valid() bool {
	return strings.TrimSpace(o.Server) != "" &&
		strings.TrimSpace(o.Incarnation) != "" &&
		nativeID(o.Session, '$') &&
		nativeID(o.Pane, '%')
}

func nativeID(id string, prefix byte) bool {
	if len(id) < 2 || id[0] != prefix {
		return false
	}
	for _, c := range id[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func sameServer(a, b Owner) bool {
	return a.Server == b.Server && a.Incarnation == b.Incarnation
}

func sameRuntime(a, b Owner) bool {
	return sameServer(a, b) && a.Session == b.Session
}

// Binding associates one configured role with a supplied native pane.
type Binding struct {
	Role    string `json:"role"`
	Owner   Owner  `json:"owner"`
	PanePID string `json:"pane_pid,omitempty"`
}

// ValidateBindings rejects missing identities, ambiguous roles, aliased panes,
// and mixed runtimes. It does not query or mutate any runtime.
func ValidateBindings(bindings []Binding) error {
	if len(bindings) == 0 {
		return ErrUnknown
	}
	roles, panes := map[string]bool{}, map[string]bool{}
	for _, b := range bindings {
		if !binding.ValidateNodeName(b.Role) || !b.Owner.valid() {
			return ErrUnknown
		}
		if !sameRuntime(bindings[0].Owner, b.Owner) {
			return ErrUnknown
		}
		if roles[b.Role] || panes[b.Owner.Pane] {
			return errors.New("ambiguous role or pane binding")
		}
		roles[b.Role], panes[b.Owner.Pane] = true, true
	}
	return nil
}

type Liveness uint8

const (
	Unknown Liveness = iota
	Alive
	Dead
)

// ResolveOwner requires runtime-verified inputs from its caller. It rejects
// conflicting live owners and unknown/failed probes. A different role pane in
// the same verified runtime is allowed. No record or mailbox is modified.
func ResolveOwner(previous *Owner, candidate Owner, probe func(Owner) (Liveness, error)) (Owner, bool, error) {
	if !candidate.valid() {
		return Owner{}, false, ErrUnknown
	}
	if previous == nil {
		return candidate, true, nil
	}
	if !previous.valid() {
		return Owner{}, false, ErrUnknown
	}
	if *previous == candidate {
		return candidate, false, nil
	}
	// PanePals uses one tmux server at a time. Session IDs are local to
	// that server, so only a different session on it can still conflict.
	if !sameServer(*previous, candidate) || previous.Session == candidate.Session {
		return candidate, true, nil
	}
	if probe == nil {
		return Owner{}, false, ErrUnknown
	}
	state, err := probe(*previous)
	if err != nil {
		return Owner{}, false, fmt.Errorf("%w: %v", ErrUnknown, err)
	}
	switch state {
	case Alive:
		return Owner{}, false, ErrOwned
	case Dead:
		return candidate, true, nil
	default:
		return Owner{}, false, ErrUnknown
	}
}
