package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/i9wa4/tmux-panepals/internal/binding"
)

// ErrNamedPeerSessionAbsent means a complete native lookup found no session
// with the requested name on the caller's tmux server.
var ErrNamedPeerSessionAbsent = errors.New("peer session is absent")

// NamedRuntime rechecks a native session name and interface role on every
// Snapshot. A name is only a route selector; the server incarnation, session
// ID, pane ID and role binding remain the authority for a file operation.
type NamedRuntime struct {
	tmux           Tmux
	name           string
	role           string
	server         string
	incarnation    string
	sessionID      string
	panePID        string
	directoryRoute bool
}

// DirectoryInterface is a verified live interface in a native tmux session.
// Root is the canonical HOME-relative directory of its interface pane.
type DirectoryInterface struct {
	Session       string
	Root          string
	Runtime       NamedRuntime
	InterfaceRole string
}

func (d DirectoryInterface) Role() string { return d.InterfaceRole }

// DirectoryInterfaces enumerates native title candidates for low-level tests.
// A title does not attest another workspace's interface configuration. Mail
// routes use Store.VerifiedDirectoryInterfaces instead.
func (t Tmux) DirectoryInterfaces(ctx context.Context, role string) ([]DirectoryInterface, error) {
	if !binding.ValidateNodeName(role) {
		return nil, ErrUnknown
	}
	caller, err := t.NamedCaller(ctx)
	if err != nil {
		return nil, err
	}
	origin, err := caller.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out, err := tmuxOutput(ctx, t.Socket, "list-sessions", "-F", "#{session_id}")
	if err != nil {
		return nil, err
	}
	var interfaces []DirectoryInterface
	seenNames, seenRoots := map[string]bool{}, map[string]bool{}
	for _, sessionID := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if !nativeID(sessionID, '$') {
			return nil, ErrUnknown
		}
		panes, err := tmuxOutput(ctx, t.Socket, "list-panes", "-s", "-t", sessionID,
			"-F", "#{session_id}\t#{pane_id}\t"+paneRoleFormat+"\t#{pane_dead}\t#{pane_pid}")
		if err != nil {
			return nil, err
		}
		count := 0
		var interfacePane, interfacePID string
		for _, pane := range strings.Split(strings.TrimSuffix(panes, "\n"), "\n") {
			parts := strings.Split(pane, "\t")
			if len(parts) != 5 || parts[0] != sessionID || !nativeID(parts[1], '%') ||
				!positivePID(parts[4]) || (parts[3] != "0" && parts[3] != "1") {
				return nil, ErrUnknown
			}
			if parts[2] == role && parts[3] == "0" {
				count++
				interfacePane, interfacePID = parts[1], parts[4]
			}
		}
		if count == 0 {
			continue
		}
		name, err := nativeSessionName(ctx, t.Socket, sessionID)
		if err != nil || seenNames[name] {
			return nil, ErrUnknown
		}
		seenNames[name] = true
		if count > 1 && sessionID != origin.Caller.Owner.Session {
			match, err := t.FindNamedPeer(ctx, name, role)
			if err != nil {
				return nil, err
			}
			interfacePane, interfacePID = match.tmux.Pane, match.panePID
		} else if count > 1 {
			for _, b := range origin.Bindings {
				if b.Role == role {
					interfacePane, interfacePID = b.Owner.Pane, b.PanePID
				}
			}
		}
		peer := t
		peer.Pane = interfacePane
		owner := origin.Caller.Owner
		runtime := NamedRuntime{peer, name, role, owner.Server, owner.Incarnation, sessionID, interfacePID, false}
		snapshot, err := runtime.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		if sessionID == owner.Session && snapshot.Root != origin.Root {
			return nil, ErrUnknown
		}
		if seenRoots[snapshot.Root] {
			return nil, errors.New("ambiguous interface workspace root")
		}
		seenRoots[snapshot.Root] = true
		interfaces = append(interfaces, DirectoryInterface{Session: name, Root: snapshot.Root, Runtime: runtime, InterfaceRole: role})
	}
	return interfaces, nil
}

// DirectDirectoryPeer selects one parent or child by canonical directory
// containment. A live interface strictly between the pair blocks shortcuts.
func DirectDirectoryPeer(interfaces []DirectoryInterface, sender, target string) (DirectoryInterface, error) {
	var from, to *DirectoryInterface
	seenSessions, seenRoots := map[string]bool{}, map[string]bool{}
	for i := range interfaces {
		if seenSessions[interfaces[i].Session] || seenRoots[interfaces[i].Root] {
			return DirectoryInterface{}, errors.New("ambiguous directory interfaces")
		}
		seenSessions[interfaces[i].Session], seenRoots[interfaces[i].Root] = true, true
		if interfaces[i].Session == sender {
			from = &interfaces[i]
		}
		if interfaces[i].Session == target {
			to = &interfaces[i]
		}
	}
	if from == nil || to == nil || from == to || !directoryContains(from.Root, to.Root) && !directoryContains(to.Root, from.Root) {
		return DirectoryInterface{}, errors.New("no direct directory interface edge")
	}
	parent, child := from.Root, to.Root
	if directoryContains(to.Root, from.Root) {
		parent, child = to.Root, from.Root
	}
	parents := nearestDirectoryParents(interfaces, child)
	if len(parents) != 1 || interfaces[parents[0]].Root != parent {
		return DirectoryInterface{}, errors.New("intermediate live interface blocks directory route")
	}
	return *to, nil
}

// Retain ties so ambiguous roots cannot silently select a session.
// Discovery supplies the candidates. Sending rechecks them at publication.
func nearestDirectoryParents(interfaces []DirectoryInterface, child string) []int {
	var nearest []int
	depth := -1
	for i := range interfaces {
		root := interfaces[i].Root
		if len(root) < depth || !directoryContains(root, child) {
			continue
		}
		if len(root) > depth {
			nearest = nil
			depth = len(root)
		}
		nearest = append(nearest, i)
	}
	return nearest
}

func directoryContains(parent, child string) bool {
	if parent == "~" {
		return strings.HasPrefix(child, "~/")
	}
	return strings.HasPrefix(child, parent+"/")
}

func (r NamedRuntime) Snapshot(ctx context.Context) (Snapshot, error) {
	snapshot, err := r.tmux.Snapshot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	owner := snapshot.Caller.Owner
	if snapshot.Caller.Role != r.role || owner.Server != r.server ||
		owner.Incarnation != r.incarnation || owner.Session != r.sessionID || snapshot.Caller.PanePID != r.panePID {
		return Snapshot{}, fmt.Errorf("%w: named runtime binding changed", ErrUnknown)
	}
	name, err := nativeSessionName(ctx, r.tmux.Socket, owner.Session)
	if err != nil || name != r.name {
		return Snapshot{}, fmt.Errorf("%w: named session changed", ErrUnknown)
	}
	return snapshot, nil
}

func (r NamedRuntime) Probe(ctx context.Context, owner Owner) (Liveness, error) {
	return r.tmux.Probe(ctx, owner)
}

// NamedCaller anchors the invocation's own pane to its current exact native
// session name. This is the source half of a cross-session interface route.
func (t Tmux) NamedCaller(ctx context.Context) (NamedRuntime, error) {
	snapshot, err := t.Snapshot(ctx)
	if err != nil {
		return NamedRuntime{}, err
	}
	name, err := nativeSessionName(ctx, t.Socket, snapshot.Caller.Owner.Session)
	if err != nil {
		return NamedRuntime{}, err
	}
	owner := snapshot.Caller.Owner
	runtime := NamedRuntime{t, name, snapshot.Caller.Role, owner.Server, owner.Incarnation, owner.Session, snapshot.Caller.PanePID, false}
	if _, err := runtime.Snapshot(ctx); err != nil {
		return NamedRuntime{}, err
	}
	return runtime, nil
}

func (r NamedRuntime) Name() string { return r.name }

// SessionIdentity remains stable when a pane is replaced but changes when the
// native session or server incarnation is replaced under the same name.
func (r NamedRuntime) SessionIdentity() string {
	return SessionIdentity(Owner{Server: r.server, Incarnation: r.incarnation, Session: r.sessionID})
}

func SessionIdentity(owner Owner) string {
	return owner.Server + "\x00" + owner.Incarnation + "\x00" + owner.Session
}

// WithDirectoryRoute requires a fresh direct-directory relation at the mail
// publication boundary.
func (r NamedRuntime) WithDirectoryRoute() NamedRuntime {
	r.directoryRoute = true
	return r
}

func verifyDirectoryRoute(ctx context.Context, store Store, source, destination NamedRuntime, from, to Snapshot) error {
	interfaces, err := store.VerifiedDirectoryInterfacesOnRoute(ctx, source.tmux, source.role, to.Root)
	if err != nil {
		return err
	}
	selected, err := DirectDirectoryPeer(interfaces, source.name, destination.name)
	if err != nil {
		return err
	}
	if selected.Role() != destination.role || selected.Root != to.Root || selected.Runtime.sessionID != destination.sessionID ||
		selected.Runtime.panePID != destination.panePID {
		return ErrUnknown
	}
	for _, candidate := range interfaces {
		if candidate.Session == source.name {
			if candidate.Root != from.Root || candidate.Runtime.sessionID != source.sessionID ||
				candidate.Runtime.panePID != source.panePID {
				return ErrUnknown
			}
			return nil
		}
	}
	return ErrUnknown
}

// FindNamedPeer uses a complete bounded native enumeration, then checks the
// candidate through the same Snapshot contract as the caller. Ambiguous or
// absent role bindings never select an arbitrary pane.
func (t Tmux) FindNamedPeer(ctx context.Context, sessionName, role string) (NamedRuntime, error) {
	if !validNativeSessionName(sessionName) || !binding.ValidateNodeName(role) {
		return NamedRuntime{}, ErrUnknown
	}
	caller, err := t.Snapshot(ctx)
	if err != nil {
		return NamedRuntime{}, err
	}
	out, err := tmuxOutput(ctx, t.Socket, "list-sessions", "-F", "#{session_id}")
	if err != nil {
		return NamedRuntime{}, err
	}
	var selected string
	for _, sessionID := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if !nativeID(sessionID, '$') {
			return NamedRuntime{}, ErrUnknown
		}
		name, err := rawNativeSessionName(ctx, t.Socket, sessionID)
		if err != nil {
			return NamedRuntime{}, err
		}
		if name == sessionName {
			if selected != "" {
				return NamedRuntime{}, errors.New("ambiguous named session")
			}
			selected = sessionID
		}
	}
	if selected == "" {
		return NamedRuntime{}, ErrNamedPeerSessionAbsent
	}
	if selected == caller.Caller.Owner.Session {
		return NamedRuntime{}, errors.New("peer session is the caller session")
	}
	out, err = tmuxOutput(ctx, t.Socket, "list-panes", "-s", "-t", selected,
		"-F", "#{session_id}\t#{pane_id}\t#{==:"+paneRoleFormat+","+role+"}\t#{pane_dead}\t#{pane_pid}\t#{window_index}\t#{pane_index}")
	if err != nil {
		return NamedRuntime{}, err
	}
	panes, err := namedPeerRolePanes(out, selected, role)
	if err != nil {
		return NamedRuntime{}, err
	}
	if len(panes) == 0 {
		return NamedRuntime{}, errors.New("peer interface role is absent")
	}
	pane := panes[0]
	if len(panes) > 1 {
		// A session name alone cannot choose between different workspaces.
		var root string
		for _, p := range panes {
			d, err := t.describe(ctx, t.Socket, p.id)
			if err != nil || d.owner.Session != selected || d.panePID != p.pid || d.role != role {
				return NamedRuntime{}, ErrUnknown
			}
			dir, err := CanonicalRoot(d.root, t.Home)
			if err != nil || (root != "" && dir != root) {
				return NamedRuntime{}, ambiguousPeerRoleBinding(t.Socket, sessionName, panes)
			}
			root = dir
			if earlierPane(p.id, pane.id) {
				pane = p
			}
		}
	}
	peer := t
	peer.Pane = pane.id
	owner := caller.Caller.Owner
	runtime := NamedRuntime{peer, sessionName, role, owner.Server, owner.Incarnation, selected, pane.pid, false}
	if _, err := runtime.Snapshot(ctx); err != nil {
		return NamedRuntime{}, err
	}
	return runtime, nil
}

// NativePeerRoot locates an addressed pane's current directory before its
// registered interface configuration is known. The role is used only to find
// a native pane; callers must verify the route and peer configuration before
// using the root to publish mail.
func (t Tmux) NativePeerRoot(ctx context.Context, sessionName, role string) (string, error) {
	probe := t
	probe.Roles = slices.Clone(t.Roles)
	if !slices.Contains(probe.Roles, role) {
		probe.Roles = append(probe.Roles, role)
	}
	peer, err := probe.FindNamedPeer(ctx, sessionName, role)
	if err != nil {
		return "", err
	}
	snapshot, err := peer.Snapshot(ctx)
	if err != nil {
		return "", err
	}
	return snapshot.Root, nil
}

func nativeSessionName(ctx context.Context, socket, sessionID string) (string, error) {
	name, err := rawNativeSessionName(ctx, socket, sessionID)
	if err != nil || !validNativeSessionName(name) {
		return "", ErrUnknown
	}
	return name, nil
}

func rawNativeSessionName(ctx context.Context, socket, sessionID string) (string, error) {
	out, err := tmuxOutput(ctx, socket, "display-message", "-p", "-t", sessionID,
		"#{session_id}\t#{session_name}")
	if err != nil {
		return "", err
	}
	identity, name, ok := strings.Cut(strings.TrimSuffix(out, "\n"), "\t")
	if !ok || identity != sessionID {
		return "", ErrUnknown
	}
	return name, nil
}

func validNativeSessionName(name string) bool {
	return name != "" && name != "." && name != ".." &&
		!strings.ContainsAny(name, ":/\\ \t\r\n\x00")
}
