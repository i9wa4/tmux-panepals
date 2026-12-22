package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/githubsync"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

const githubSyncIntakeScans = 8

// githubSyncHome is the directory for github-sync's local records, under the
// user's state home, outside the channel root and PanePals' internal store.
func githubSyncHome() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" || !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("sync-gh-issue needs an absolute state directory (set XDG_STATE_HOME or HOME)")
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "panepals", "github-sync"), nil
}

// githubSyncState keeps the single old mixed-case file, if one exists, and
// refuses conflicting nonempty variants of the same canonical Issue.
func githubSyncState(issue githubsync.Issue) (string, error) {
	home, err := githubSyncHome()
	if err != nil {
		return "", err
	}
	canonical := filepath.Join(home, strings.ToLower(issue.Owner), strings.ToLower(issue.Repo), fmt.Sprintf("%d.json", issue.Number))
	owners, err := os.ReadDir(home)
	if errors.Is(err, os.ErrNotExist) {
		return canonical, nil
	}
	if err != nil {
		return "", err
	}
	var found []string
	for _, owner := range owners {
		if !owner.IsDir() || !strings.EqualFold(owner.Name(), issue.Owner) {
			continue
		}
		repos, err := os.ReadDir(filepath.Join(home, owner.Name()))
		if err != nil {
			return "", err
		}
		for _, repo := range repos {
			if !repo.IsDir() || !strings.EqualFold(repo.Name(), issue.Repo) {
				continue
			}
			path := filepath.Join(home, owner.Name(), repo.Name(), fmt.Sprintf("%d.json", issue.Number))
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return "", err
			}
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("sync-gh-issue state path %s is not a regular file", path)
			}
			if info.Size() > 0 {
				found = append(found, path)
			}
		}
	}
	if len(found) > 1 {
		return "", fmt.Errorf("sync-gh-issue found conflicting mixed-case state files for %s; inspect them before continuing", issue.URL())
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return canonical, nil
}

// githubSyncBinding is the claim file of one external binding.
func githubSyncBinding(b workspace.ExternalBinding) (string, error) {
	home, err := githubSyncHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "bindings", b.Key()+".json"), nil
}

func (c workspaceCommand) githubSyncExternalBinding(ctx context.Context) (workspace.NamedRuntime, workspace.ExternalBinding, error) {
	if !c.source.Builtin || c.topology.ExternalRoot != "" {
		rt, b, err := c.externalBinding(ctx)
		b.GitHub = true
		b.Senders = c.remoteAllowedSenders()
		return rt, b, err
	}
	rt, err := c.namedCaller(ctx)
	if err != nil {
		return rt, workspace.ExternalBinding{}, err
	}
	node := c.topology.InterfaceNode
	if node == "" || node != c.caller.Caller.Role {
		return rt, workspace.ExternalBinding{}, errors.New("sync-gh-issue requires the verified interface pane")
	}
	b := embeddedGithubSyncBinding(c.mail.Store.StateRoot, c.caller.Root, rt.Name(), node)
	b.Senders = c.remoteAllowedSenders()
	return rt, b, nil
}

func (c workspaceCommand) remoteAllowedSenders() []string {
	senders := []string{c.topology.InterfaceNode}
	for from, targets := range c.topology.Edges {
		for _, to := range targets {
			if to == c.topology.InterfaceNode && from != c.topology.InterfaceNode {
				senders = append(senders, from)
				break
			}
		}
	}
	return senders
}

func (c workspaceCommand) remoteBinding(ctx context.Context) (workspace.NamedRuntime, workspace.ExternalBinding, error) {
	rt, err := c.namedCaller(ctx)
	if err != nil {
		return rt, workspace.ExternalBinding{}, err
	}
	interfaceNode := c.topology.InterfaceNode
	if interfaceNode == "" {
		return rt, workspace.ExternalBinding{}, errors.New("remote recipient has no configured interface")
	}
	allowed := false
	for _, sender := range c.remoteAllowedSenders() {
		allowed = allowed || sender == c.caller.Caller.Role
	}
	if !allowed {
		return rt, workspace.ExternalBinding{}, errors.New("recipient is not a configured outgoing edge")
	}
	var b workspace.ExternalBinding
	switch {
	case c.topology.ExternalRoot != "":
		b = workspace.ExternalBinding{Root: c.topology.ExternalRoot, Workspace: c.topology.ExternalWorkspace, Session: c.topology.ExternalSession, Node: interfaceNode}
	case c.source.Builtin:
		b = embeddedGithubSyncBinding(c.mail.Store.StateRoot, c.caller.Root, rt.Name(), interfaceNode)
	default:
		b = workspace.ExternalBinding{Workspace: c.caller.Root, Session: rt.Name(), Node: interfaceNode}
	}
	if b.Workspace != c.caller.Root || b.Session != rt.Name() {
		return rt, b, errors.New("external channel is not configured for this workspace/session")
	}
	b.Senders = c.remoteAllowedSenders()
	return rt, b, nil
}

func embeddedGithubSyncBinding(stateRoot, root, session, node string) workspace.ExternalBinding {
	b := workspace.ExternalBinding{Workspace: root, Session: session, Node: node, GitHub: true}
	// Derive the private channel directory from the native identity, before
	// adding its path to the binding key used by the Issue claim and mail.
	b.Root = filepath.Join(filepath.Dir(stateRoot), "panepals-github-sync", b.Key())
	return b
}

// externalSyncChannel adapts the verified external channel to the pass.
type externalSyncChannel struct {
	c     workspaceCommand
	rt    workspace.NamedRuntime
	b     workspace.ExternalBinding
	issue string
}

func (g externalSyncChannel) Deliver(ctx context.Context, name string, text []byte) (bool, error) {
	var wrote bool
	err := retryWorkspaceAdmission(ctx, func() (bool, error) {
		var err error
		wrote, err = g.c.mail.DeliverExternalInputForIssue(ctx, g.rt, g.b, name, text, g.issue)
		return !wrote, err
	})
	return wrote, err
}

func (g externalSyncChannel) DeliverReply(ctx context.Context, name string, text []byte, sourceID string) (bool, error) {
	var wrote bool
	err := retryWorkspaceAdmission(ctx, func() (bool, error) {
		var err error
		wrote, err = g.c.mail.DeliverExternalReplyForIssue(ctx, g.rt, g.b, name, text, g.issue, sourceID)
		return !wrote, err
	})
	return wrote, err
}

// Intake is the same scan as channel-sync, repeated while more items remain.
func (g externalSyncChannel) Intake(ctx context.Context) error {
	if err := g.c.prepareRecipientContext(ctx, g.c.topology.InterfaceNode, false); err != nil {
		return err
	}
	for scan := 0; scan < githubSyncIntakeScans; scan++ {
		var result workspace.ExternalSync
		err := retryWorkspaceAdmission(ctx, func() (bool, error) {
			var err error
			result, err = g.c.mail.SyncExternal(ctx, g.rt, g.b)
			return len(result.Accepted) == 0 && len(result.Published) == 0, err
		})
		if err != nil {
			return err
		}
		if g.b.Slack != "" {
			for _, item := range result.Accepted {
				if n := item.Notification; n != nil {
					slackLog("INFO", "notification=%s pane=%s reason=%s", n.Status, n.Pane, n.Reason)
				}
			}
		}
		if !result.More {
			return nil
		}
	}
	return errors.New("channel intake still has more items; run the sync command again")
}

func (g externalSyncChannel) Reports(ctx context.Context) ([]githubsync.Report, error) {
	var reports []workspace.ExternalReport
	// ExternalReports returns ErrBusy only when WithVerified fails to acquire
	// the workspace lock, before recovery or report reads can mutate state.
	err := retryWorkspaceAdmission(ctx, func() (bool, error) {
		var err error
		reports, err = g.c.mail.ExternalReports(ctx, g.rt, g.b)
		return true, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]githubsync.Report, 0, len(reports))
	for _, report := range reports {
		out = append(out, githubsync.Report{ID: report.ID, Body: report.Body, SourceFile: report.SourceFile, Fresh: report.Fresh, FreshIssue: report.FreshIssue, ParentIssue: report.ParentIssue, CreatedAt: report.CreatedAt})
	}
	return out, nil
}

const githubDaemonEnv = "PANEPALS_INTERNAL_GITHUB_DAEMON"

// A joined error can also contain a failed reservation renewal. Never hide
// that failure, or infer lock contention from stderr or a generic timeout.
func githubLockContention(err error) bool {
	if err == nil {
		return false
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		for _, cause := range causes {
			if !githubLockContention(cause) {
				return false
			}
		}
		return len(causes) > 0
	}
	if err == githubsync.ErrStateBusy || err == workspace.ErrBusy || err == errAdmissionTimeout {
		return true
	}
	return githubLockContention(errors.Unwrap(err))
}

// RunWorkspaceGithubSync performs one bounded pass for one Issue and exits.
// A rate limit or GitHub outage prints one line to stderr and exits 0; only
// real errors return an error. A pass that changed nothing prints nothing.
func RunWorkspaceGithubSync(args []string) error {
	return githubPassResult(runGithubSyncPass(args))
}

func githubPassResult(err error) error {
	if os.Getenv(githubDaemonEnv) == "1" && githubLockContention(err) {
		_, logErr := fmt.Fprintf(os.Stderr, "lock contention: %v; retry on next scheduled pass\n", err)
		return logErr
	}
	return err
}

func runGithubSyncPass(args []string) error {
	f := newWorkspaceFlags("sync-gh-issue")
	source, err := f.source(args)
	if err != nil {
		return fmt.Errorf("sync-gh-issue accepts one ISSUE_URL in the verified interface pane (daemon: panepals daemon -- sync-gh-issue ISSUE_URL); do not pass --to: %w", err)
	}
	if f.fs.NArg() != 1 {
		return errors.New("sync-gh-issue requires exactly one ISSUE_URL; run in the verified interface pane as: panepals sync-gh-issue https://github.com/OWNER/REPO/issues/NUMBER (daemon: panepals daemon -- sync-gh-issue ISSUE_URL); no --to flag")
	}
	issue, err := githubsync.ParseIssueURL(f.fs.Arg(0))
	if err != nil {
		return err
	}
	statePath, err := githubSyncState(issue)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	c, err := openWorkspaceCommand(ctx, source)
	if err != nil {
		return err
	}
	defer c.refreshStatusAfterOperation()
	rt, b, err := c.githubSyncExternalBinding(ctx)
	if err != nil {
		return err
	}
	if b.GitHub {
		if err := os.MkdirAll(filepath.Dir(b.Root), 0o700); err != nil {
			return err
		}
	}
	bindingPath, err := githubSyncBinding(b)
	if err != nil {
		return err
	}
	home, err := githubSyncHome()
	if err != nil {
		return err
	}
	lifetime, err := githubsync.BuiltinReservationLifetime(ctx)
	if err != nil {
		return err
	}
	reservation := &githubsync.ReservationOptions{
		RegistryPath: filepath.Join(home, "reservations.json"),
		Workspace:    b.Workspace, Session: b.Session, Identity: rt.SessionIdentity(), BindingKey: b.Key(), Lifetime: lifetime,
		LegacyBindingPath: bindingPath, StatePathFor: githubSyncState,
		WithVerified: func(fn func() error) error {
			return retryWorkspaceAdmission(ctx, func() (bool, error) {
				err := c.mail.Store.WithVerified(ctx, rt, func(_ *os.Root, snapshot workspace.Snapshot) error {
					if snapshot.Root != b.Workspace || snapshot.Caller.Role != c.topology.InterfaceNode || rt.Name() != b.Session {
						return workspace.ErrUnknown
					}
					return fn()
				})
				return true, err
			})
		},
	}
	result, err := githubsync.Run(ctx, githubsync.Options{
		Issue: issue, StatePath: statePath, BindingPath: bindingPath, Reservation: reservation,
		Client: githubsync.GhClient{}, Channel: externalSyncChannel{c: c, rt: rt, b: b, issue: strings.ToLower(issue.URL())}, Stderr: os.Stderr,
	})
	if err != nil {
		return err
	}
	if result.Delivered > 0 || result.Posted > 0 {
		return json.NewEncoder(os.Stdout).Encode(map[string]int{"delivered": result.Delivered, "posted": result.Posted})
	}
	return nil
}
