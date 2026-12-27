package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/binding"
)

// tmux assigns monotonically increasing decimal IDs without leading zeros.
// Compare lengths first so %2 wins over %10 regardless of window order.
func earlierPane(a, b string) bool {
	return b == "" || len(a) < len(b) || (len(a) == len(b) && a < b)
}

const paneRoleFormat = "#{?#{!=:#{@panepals_role},},#{@panepals_role},#{pane_title}}"

// Select once per session and workspace, before validating caller or target.
// An existing pin is still checked against the winner, never reassigned.
func firstRoleBindings(all []Binding) []Binding {
	indexes := make(map[string]int, len(all))
	selected := all[:0]
	for _, b := range all {
		if i, ok := indexes[b.Role]; ok {
			if earlierPane(b.Owner.Pane, selected[i].Owner.Pane) {
				selected[i] = b
			}
			continue
		}
		indexes[b.Role] = len(selected)
		selected = append(selected, b)
	}
	return selected
}

// Tmux verifies only the caller's server and session. Socket and Pane must come
// from the invocation's established tmux context, never from a pane title.
type Tmux struct {
	Socket            string
	Pane              string
	Home              string
	Roles             []string
	ConfigPath        string
	BuiltinConfig     bool
	ConfigFingerprint string
	// AllowPlainCaller is used only by scheduler commands. It verifies the
	// invoking native pane without treating its title as a routing role.
	AllowPlainCaller bool
	// HeartbeatTarget selects the only role whose ambiguity can block this
	// reminder. A populated owner pins it to the first verified native pane.
	HeartbeatTarget Binding
	// HeartbeatCaller pins the physical pane and workspace across rechecks.
	HeartbeatCaller CallerIdentity
}

// CallerIdentity is the physical heartbeat caller, independent of its title.
type CallerIdentity struct {
	Root    string
	Binding Binding
}

// Verify checks a daemon's original caller before launching another child.
func (c CallerIdentity) Verify(ctx context.Context, home string) error {
	t := Tmux{Socket: c.Binding.Owner.Server, Pane: c.Binding.Owner.Pane, Home: home}
	_, err := t.physicalCaller(ctx, c)
	return err
}

func (t Tmux) physicalCaller(ctx context.Context, expected CallerIdentity) (CallerIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	desc, err := t.describe(ctx, t.Socket, t.Pane)
	if err != nil {
		return CallerIdentity{}, err
	}
	return t.callerIdentity(desc, expected)
}

func (t Tmux) callerIdentity(desc tmuxDescription, expected CallerIdentity) (CallerIdentity, error) {
	root, err := CanonicalRoot(desc.root, t.Home)
	if err != nil {
		return CallerIdentity{}, err
	}
	fresh := CallerIdentity{Root: root, Binding: Binding{Owner: desc.owner, PanePID: desc.panePID}}
	if expected != (CallerIdentity{}) && fresh != expected {
		return CallerIdentity{}, fmt.Errorf("%w: heartbeat caller identity changed", ErrUnknown)
	}
	return fresh, nil
}

// Snapshot is fresh runtime evidence, not a durable registration or a lock.
type Snapshot struct {
	Root              string
	ConfigPath        string
	BuiltinConfig     bool
	ConfigFingerprint string
	Caller            Binding
	PlainCaller       bool
	HeartbeatTarget   Binding
	Bindings          []Binding
	// AbsentRoles are configured roles proven absent by a complete native pane
	// enumeration. A failed enumeration returns an error instead.
	AbsentRoles []string
}

// Snapshot uses the verified native agent pane's working directory, rather
// than the session's old creation directory or a tool subprocess's cwd.
// Rechecking both native identity and socket identity rejects an intervening
// server/session replacement. All probes have a shared two-second deadline.
func (t Tmux) Snapshot(ctx context.Context) (snapshot Snapshot, retErr error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	defer func() {
		// Preserve an exhausted probe budget instead of reporting a runtime
		// replacement. Receipt-only recovery can retry a timed-out read while
		// continuing to reject actual native identity changes.
		if retErr != nil && ctx.Err() != nil {
			retErr = ctx.Err()
		}
	}()
	if !filepath.IsAbs(t.Socket) || !nativeID(t.Pane, '%') {
		return Snapshot{}, fmt.Errorf("%w: explicit tmux socket and native pane required", ErrUnknown)
	}
	roles := make(map[string]bool, len(t.Roles))
	for _, role := range t.Roles {
		if !binding.ValidateNodeName(role) || roles[role] {
			return Snapshot{}, fmt.Errorf("%w: invalid or duplicate configured role", ErrUnknown)
		}
		roles[role] = true
	}
	first, err := t.describe(ctx, t.Socket, t.Pane)
	if err != nil {
		return Snapshot{}, err
	}
	identity, err := t.callerIdentity(first, t.HeartbeatCaller)
	if err != nil {
		return Snapshot{}, err
	}
	root := identity.Root
	out, err := tmuxOutput(ctx, t.Socket, "list-panes", "-s", "-t", first.owner.Session,
		"-F", "#{session_id}\t#{pane_id}\t"+paneRoleFormat+"\t#{pane_dead}\t#{pane_pid}\t#{pane_current_path}")
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: list caller session panes: %v", ErrUnknown, err)
	}
	result := Snapshot{Root: root, ConfigPath: t.ConfigPath, BuiltinConfig: t.BuiltinConfig, ConfigFingerprint: t.ConfigFingerprint}
	liveRoles := make(map[string]bool, len(roles))
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 6 || fields[0] != first.owner.Session || !nativeID(fields[1], '%') {
			return Snapshot{}, fmt.Errorf("%w: malformed native pane identity", ErrUnknown)
		}
		if fields[1] == t.Pane && t.AllowPlainCaller {
			if fields[3] != "0" || !positivePID(fields[4]) || fields[4] != first.panePID {
				return Snapshot{}, fmt.Errorf("%w: malformed plain caller identity", ErrUnknown)
			}
			peerRoot, rootErr := CanonicalRoot(fields[5], t.Home)
			if rootErr != nil || peerRoot != root {
				return Snapshot{}, fmt.Errorf("%w: plain caller workspace changed", ErrUnknown)
			}
			result.Caller = identity.Binding
			result.PlainCaller = true
			if t.HeartbeatTarget.Role != "" {
				// The caller's title supplies no role evidence. A separately
				// verified same-pane pin still competes with other candidates.
				candidate := result.Caller
				candidate.Role = t.HeartbeatTarget.Role
				if candidate == t.HeartbeatTarget {
					result.Bindings = append(result.Bindings, candidate)
					liveRoles[candidate.Role] = true
				}
				continue
			}
		}
		// Heartbeat is a logical mail sender, not a physical role binding.
		// Arbitrary panes with that title must not create a singleton gate.
		if fields[2] == "heartbeat" || !roles[fields[2]] {
			continue
		}
		if fields[3] == "1" {
			continue
		}
		if fields[3] != "0" {
			return Snapshot{}, fmt.Errorf("%w: malformed pane liveness", ErrUnknown)
		}
		// A present role elsewhere is not verified absent here. In particular,
		// an approver with unavailable/different directory cannot authorize an
		// advisory downgrade. Only this workspace contributes local bindings.
		liveRoles[fields[2]] = true
		peerRoot, rootErr := CanonicalRoot(fields[5], t.Home)
		if rootErr != nil || peerRoot != root {
			continue
		}
		owner := first.owner
		owner.Pane = fields[1]
		if !positivePID(fields[4]) {
			return Snapshot{}, fmt.Errorf("%w: malformed pane process identity", ErrUnknown)
		}
		item := Binding{Role: fields[2], Owner: owner, PanePID: fields[4]}
		result.Bindings = append(result.Bindings, item)
		liveRoles[fields[2]] = true
		if fields[1] == t.Pane && !t.AllowPlainCaller {
			result.Caller = item
		}
	}
	result.Bindings = firstRoleBindings(result.Bindings)
	if !result.PlainCaller && !slices.Contains(result.Bindings, result.Caller) {
		return Snapshot{}, fmt.Errorf("%w: caller is not the selected live role pane", ErrUnknown)
	}
	if t.HeartbeatTarget.Role != "" {
		if err := result.scopeHeartbeat(t.HeartbeatTarget); err != nil {
			return Snapshot{}, err
		}
	}
	if err := ValidateBindings(result.Bindings); err != nil {
		return Snapshot{}, err
	}
	for _, role := range t.Roles {
		if !liveRoles[role] {
			result.AbsentRoles = append(result.AbsentRoles, role)
		}
	}
	if !result.Caller.Owner.valid() {
		return Snapshot{}, fmt.Errorf("%w: caller pane has no unique configured role", ErrUnknown)
	}
	last, err := t.describe(ctx, t.Socket, t.Pane)
	if t.HeartbeatTarget.Role != "" {
		last.role = first.role
	}
	if err != nil || first != last {
		return Snapshot{}, fmt.Errorf("%w: runtime changed during verification", ErrUnknown)
	}
	return result, nil
}

// scopeHeartbeat keeps unique live roles for registration and requires one
// verified target. Ambiguous off-route panes cannot become routing bindings.
func (s *Snapshot) scopeHeartbeat(pin Binding) error {
	counts, panes := map[string]int{}, map[string]bool{}
	for _, b := range s.Bindings {
		if panes[b.Owner.Pane] {
			return errors.New("ambiguous role or pane binding")
		}
		panes[b.Owner.Pane] = true
		counts[b.Role]++
		if b.Role == pin.Role {
			s.HeartbeatTarget = b
		}
	}
	if counts[pin.Role] > 1 {
		return errors.New("ambiguous role or pane binding")
	}
	if counts[pin.Role] == 0 || (pin.Owner != (Owner{}) && s.HeartbeatTarget != pin) {
		return fmt.Errorf("%w: heartbeat recipient has no matching verified local binding", ErrUnknown)
	}
	unique := s.Bindings[:0]
	for _, b := range s.Bindings {
		if counts[b.Role] == 1 {
			unique = append(unique, b)
		}
	}
	s.Bindings = unique
	return nil
}

// FindUniqueRolePane selects a live role pane in the invoking plain pane's
// session and workspace. The selected pane is reverified by Snapshot; a later
// child invocation performs its normal identity and route checks again.
func (t Tmux) FindUniqueRolePane(ctx context.Context, allowed []string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if !filepath.IsAbs(t.Socket) || !nativeID(t.Pane, '%') {
		return "", "", fmt.Errorf("%w: explicit tmux socket and native pane required", ErrUnknown)
	}
	first, err := t.describe(ctx, t.Socket, t.Pane)
	if err != nil {
		return "", "", err
	}
	root, err := CanonicalRoot(first.root, t.Home)
	if err != nil {
		return "", "", err
	}
	wanted := make(map[string]bool, len(allowed))
	for _, role := range allowed {
		wanted[role] = true
	}
	for _, role := range t.Roles {
		if first.role == role {
			if !wanted[role] {
				return "", "", fmt.Errorf("%w: daemon startup caller role %s is not eligible for this task", ErrUnknown, role)
			}
			snapshot, err := t.Snapshot(ctx)
			if err != nil || snapshot.Root != root || snapshot.Caller.Role != role || snapshot.Caller.Owner != first.owner {
				return "", "", fmt.Errorf("%w: daemon caller pane could not be verified: %v", ErrUnknown, err)
			}
			return t.Pane, role, nil
		}
	}
	out, err := tmuxOutput(ctx, t.Socket, "list-panes", "-s", "-t", first.owner.Session,
		"-F", "#{session_id}\t#{pane_id}\t"+paneRoleFormat+"\t#{pane_dead}\t#{pane_pid}\t#{pane_current_path}")
	if err != nil {
		return "", "", fmt.Errorf("%w: list caller session panes: %v", ErrUnknown, err)
	}
	candidates := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 6 || fields[0] != first.owner.Session || !nativeID(fields[1], '%') {
			return "", "", fmt.Errorf("%w: malformed native pane identity", ErrUnknown)
		}
		if !wanted[fields[2]] || fields[3] == "1" {
			continue
		}
		if fields[3] != "0" || !positivePID(fields[4]) {
			return "", "", fmt.Errorf("%w: malformed candidate pane identity", ErrUnknown)
		}
		peerRoot, rootErr := CanonicalRoot(fields[5], t.Home)
		if rootErr == nil && peerRoot == root {
			if earlierPane(fields[1], candidates[fields[2]]) {
				candidates[fields[2]] = fields[1]
			}
		}
	}
	if len(candidates) != 1 {
		return "", "", fmt.Errorf("%w: daemon startup requires exactly one live eligible role pane in this session and workspace (found %d)", ErrUnknown, len(candidates))
	}
	selected := t
	var role string
	for role, selected.Pane = range candidates {
		break
	}
	expectedOwner := first.owner
	expectedOwner.Pane = selected.Pane
	snapshot, err := selected.Snapshot(ctx)
	if err != nil {
		return "", "", err
	}
	last, err := t.describe(ctx, t.Socket, t.Pane)
	if err != nil || first != last || snapshot.Root != root ||
		snapshot.Caller.Role != role || snapshot.Caller.Owner != expectedOwner {
		return "", "", fmt.Errorf("%w: daemon pane identity changed during verification", ErrUnknown)
	}
	return selected.Pane, role, nil
}

type tmuxDescription struct {
	owner   Owner
	root    string
	role    string
	panePID string
}

func (t Tmux) describe(ctx context.Context, socket, pane string) (tmuxDescription, error) {
	out, err := tmuxOutput(ctx, socket, "display-message", "-p", "-t", pane,
		"#{socket_path}\t#{pid}\t#{start_time}\t#{session_id}\t#{pane_id}\t#{pane_current_path}\t#{pane_dead}\t"+paneRoleFormat+"\t#{pane_pid}")
	if err != nil {
		return tmuxDescription{}, fmt.Errorf("%w: verify native tmux identity: %v", ErrUnknown, err)
	}
	fields := strings.Split(strings.TrimSuffix(out, "\n"), "\t")
	if len(fields) != 9 || !nativeID(fields[3], '$') || fields[4] != pane || fields[6] != "0" || !positivePID(fields[8]) {
		return tmuxDescription{}, fmt.Errorf("%w: incomplete tmux identity", ErrUnknown)
	}
	server, incarnation, err := serverIdentity(socket, fields[0], fields[1], fields[2])
	if err != nil {
		return tmuxDescription{}, err
	}
	return tmuxDescription{owner: Owner{server, incarnation, fields[3], fields[4]}, root: fields[5], role: fields[7], panePID: fields[8]}, nil
}

func positivePID(value string) bool {
	pid, err := strconv.Atoi(value)
	return err == nil && pid > 0 && strconv.Itoa(pid) == value
}

// serverIdentity combines the canonical socket namespace, server PID/start
// time, and socket device/inode/nanosecond modification time. PID or
// session name alone cannot identify a runtime. Socket ownership is verified.
func serverIdentity(requested, reported, pidText, started string) (string, string, error) {
	pid, pidErr := strconv.Atoi(pidText)
	start, startErr := strconv.ParseInt(started, 10, 64)
	if pidErr != nil || pid <= 0 || startErr != nil || start <= 0 {
		return "", "", ErrUnknown
	}
	socket, err := filepath.EvalSymlinks(requested)
	if err != nil || !filepath.IsAbs(reported) {
		return "", "", ErrUnknown
	}
	actual, err := filepath.EvalSymlinks(reported)
	if err != nil || actual != socket {
		return "", "", ErrUnknown
	}
	info, err := os.Lstat(socket)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return "", "", ErrUnknown
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return "", "", ErrUnknown
	}
	incarnation := fmt.Sprintf("%d:%d:%d:%d:%d", pid, start, stat.Dev, stat.Ino, info.ModTime().UnixNano())
	return socket, incarnation, nil
}

// Probe distinguishes verified absence from lookup failure. A live session
// retains ownership even when its former role pane has disappeared. A server
// lookup failure is never treated as death while its process may still exist.
func (t Tmux) Probe(ctx context.Context, old Owner) (Liveness, error) {
	if !old.valid() || !filepath.IsAbs(old.Server) {
		return Unknown, ErrUnknown
	}
	parts := strings.Split(old.Incarnation, ":")
	if len(parts) != 5 {
		return Unknown, ErrUnknown
	}
	for _, part := range parts {
		value, err := strconv.ParseUint(part, 10, 64)
		if err != nil || strconv.FormatUint(value, 10) != part {
			return Unknown, ErrUnknown
		}
	}
	pid, err := strconv.Atoi(parts[0])
	if err != nil || pid <= 0 {
		return Unknown, ErrUnknown
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, probeErr := tmuxOutput(ctx, old.Server, "display-message", "-p",
		"#{socket_path}\t#{pid}\t#{start_time}")
	if probeErr != nil {
		if processLiveness(pid) == Dead {
			return Dead, nil
		}
		return Unknown, fmt.Errorf("%w: cannot verify previous server", ErrUnknown)
	}
	fields := strings.Split(strings.TrimSuffix(out, "\n"), "\t")
	if len(fields) != 3 {
		return Unknown, ErrUnknown
	}
	server, incarnation, err := serverIdentity(old.Server, fields[0], fields[1], fields[2])
	if err != nil {
		return Unknown, err
	}
	if server != old.Server || incarnation != old.Incarnation {
		// A different tmux now serves the caller's verified socket. The old
		// binding is gone even if another process has reused its PID.
		if server == old.Server && fields[1] != parts[0] {
			if current, err := filepath.EvalSymlinks(t.Socket); err == nil && current == server {
				return Dead, nil
			}
		}
		if fields[1] == parts[0] && fields[2] != parts[1] || processLiveness(pid) == Dead {
			return Dead, nil
		}
		return Unknown, fmt.Errorf("%w: server incarnation differs but old process may exist", ErrUnknown)
	}
	out, err = tmuxOutput(ctx, old.Server, "list-sessions", "-F", "#{session_id}")
	if err != nil {
		return Unknown, fmt.Errorf("%w: cannot verify previous session", ErrUnknown)
	}
	for _, session := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if !nativeID(session, '$') {
			return Unknown, ErrUnknown
		}
		if session == old.Session {
			return Alive, nil
		}
	}
	return Dead, nil
}

func processLiveness(pid int) Liveness {
	if pid <= 0 {
		return Unknown
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return Unknown
	}
	defer func() { _ = proc.Release() }()
	err = proc.Signal(syscall.Signal(0))
	switch {
	case err == nil, errors.Is(err, syscall.EPERM):
		return Alive
	case errors.Is(err, syscall.ESRCH), errors.Is(err, os.ErrProcessDone):
		return Dead
	default:
		return Unknown
	}
}

// Refuse oversized output rather than silently validating a truncated identity.
type tmuxBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *tmuxBuffer) Write(p []byte) (int, error) {
	limit := b.limit
	if limit == 0 {
		limit = 64 * 1024
	}
	if b.Len()+len(p) > limit {
		b.exceeded = true
		return 0, errors.New("tmux identity output exceeds limit")
	}
	return b.Buffer.Write(p)
}

func tmuxOutput(ctx context.Context, socket string, args ...string) (string, error) {
	return tmuxOutputLimited(ctx, 64*1024, socket, args...)
}

func tmuxOutputLimited(ctx context.Context, limit int, socket string, args ...string) (string, error) {
	// Preserve machine-readable tabs and UTF-8 paths independently of locale.
	cmd := exec.CommandContext(ctx, "tmux", append([]string{"-u", "-S", socket}, args...)...)
	cmd.WaitDelay = 100 * time.Millisecond
	stdout, stderr := tmuxBuffer{limit: limit}, tmuxBuffer{limit: 8 * 1024}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	if stdout.exceeded || stderr.exceeded || stdout.Len() >= limit {
		return "", errors.New("tmux identity output exceeds limit")
	}
	return stdout.String(), nil
}
