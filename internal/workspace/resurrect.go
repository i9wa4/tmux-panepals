package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/i9wa4/tmux-panepals/internal/binding"
)

// tmux-resurrect ignores this record. One slot per pane row (including
// unassigned panes) makes role-only changes visible to its snapshot comparison.
const roleMarker = "#panepals-roles-v1\t"

func roleTrailer(snapshot string, roles []string) string {
	slots := strings.Join(roles, "\t")
	return fmt.Sprintf("%s%x\t%s\n", roleMarker, sha256.Sum256([]byte(snapshot+roleMarker+slots)), slots)
}

type paneSlot struct {
	session, window, index string
}

type rolePane struct {
	id, dir, role string
}

// Use only pane-local options. The routing fallback to pane_title and
// inherited options must never become saved assignments.
func rolePanes(ctx context.Context, server ServerContext) (map[paneSlot]rolePane, error) {
	const format = "#{pid}\t#{session_name}\t#{window_index}\t#{pane_index}\t#{pane_id}\t#{pane_current_path}\t#{pane_dead}\t#{window_linked}"
	out, err := tmuxOutput(ctx, server.Socket, "list-panes", "-a", "-F", format)
	if err != nil {
		return nil, err
	}
	panes := make(map[paneSlot]rolePane)
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 8 || f[0] != fmt.Sprint(server.PID) || !nativeID(f[4], '%') || f[6] != "0" || f[7] != "0" {
			return nil, errors.New("unexpected server, dead pane or linked window")
		}
		key := paneSlot{f[1], f[2], f[3]}
		if _, exists := panes[key]; exists {
			return nil, errors.New("ambiguous live pane")
		}
		value, err := tmuxOutput(ctx, server.Socket, "show-options", "-pqv", "-t", f[4], "@panepals_role")
		if err != nil {
			return nil, err
		}
		role := strings.TrimSuffix(value, "\n")
		if role != "" && !binding.ValidateNodeName(role) {
			return nil, errors.New("invalid local role")
		}
		panes[key] = rolePane{f[4], f[5], role}
	}
	return panes, nil
}

// Match the entire saved layout before writing anything. A bootstrap
// session can still exist, but a saved window must have exactly its old panes.
func matchRolePanes(snapshot string, live map[paneSlot]rolePane) ([]rolePane, error) {
	var ordered []rolePane
	windows := make(map[[2]string]bool)
	for line := range strings.Lines(snapshot) {
		if !strings.HasPrefix(line, "pane\t") {
			continue
		}
		f := strings.SplitN(line, "\t", 11)
		if len(f) != 11 || !strings.HasPrefix(f[7], ":/") {
			return nil, errors.New("invalid tmux-resurrect pane row")
		}
		key := paneSlot{f[1], f[2], f[5]}
		pane, ok := live[key]
		if !ok || pane.dir != strings.ReplaceAll(f[7][1:], "\\ ", " ") {
			return nil, fmt.Errorf("missing, duplicate or mismatched pane %s:%s.%s", key.session, key.window, key.index)
		}
		ordered = append(ordered, pane)
		delete(live, key)
		windows[[2]string{key.session, key.window}] = true
	}
	if len(ordered) == 0 {
		return nil, errors.New("snapshot contains no panes")
	}
	for key := range live {
		if windows[[2]string{key.session, key.window}] {
			return nil, errors.New("extra pane in restored window")
		}
	}
	return ordered, nil
}

// ResurrectRoles runs inside a tmux-resurrect hook. Only the save hook
// writes the newly generated regular file. Restore can read its "last" link.
func ResurrectRoles(ctx context.Context, server ServerContext, path string, restore bool) error {
	if !filepath.IsAbs(path) {
		return errors.New("expected an absolute tmux-resurrect snapshot path")
	}
	flags := os.O_RDONLY | syscall.O_NONBLOCK
	if !restore {
		flags = os.O_RDWR | os.O_APPEND | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	}
	file, err := os.OpenFile(path, flags, 0)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("expected a regular tmux-resurrect snapshot")
	}
	const maxSnapshot = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(file, maxSnapshot+1))
	if err != nil || len(raw) > maxSnapshot || len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return errors.New("unreadable, incomplete or oversized tmux-resurrect snapshot")
	}
	snapshot, trailer, found := strings.Cut(string(raw), "\n"+roleMarker)
	if found != restore {
		return errors.New("expected a fresh snapshot for save or an annotated snapshot for restore")
	}
	var roles []string
	if restore {
		snapshot += "\n"
		_, slots, ok := strings.Cut(strings.TrimSuffix(trailer, "\n"), "\t")
		roles = strings.Split(slots, "\t")
		if !ok || strings.Contains(slots, "\n") || roleMarker+trailer != roleTrailer(snapshot, roles) {
			return errors.New("role record does not match snapshot")
		}
	}
	live, err := rolePanes(ctx, server)
	if err != nil {
		return err
	}
	panes, err := matchRolePanes(snapshot, live)
	if err != nil {
		return err
	}
	if !restore {
		for _, pane := range panes {
			roles = append(roles, pane.role)
		}
		_, err = file.WriteString(roleTrailer(snapshot, roles))
		return err
	}
	if len(panes) != len(roles) {
		return errors.New("role count does not match snapshot")
	}
	for i, role := range roles {
		if (role != "" && !binding.ValidateNodeName(role)) || (panes[i].role != "" && panes[i].role != role) {
			return errors.New("invalid or conflicting pane role")
		}
	}
	for i, role := range roles {
		if role != "" && panes[i].role == "" {
			if _, err := tmuxOutput(ctx, server.Socket, "set-option", "-op", "-t", panes[i].id, "@panepals_role", role); err != nil {
				return err
			}
		}
	}
	return nil
}
