package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
			return "", errors.New("github-sync needs an absolute state directory (set XDG_STATE_HOME or HOME)")
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "panepals", "github-sync"), nil
}

// githubSyncState is the one state file of an Issue.
func githubSyncState(issue githubsync.Issue) (string, error) {
	home, err := githubSyncHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, issue.Owner, issue.Repo, fmt.Sprintf("%d.json", issue.Number)), nil
}

// githubSyncBinding is the claim file of one external binding.
func githubSyncBinding(b workspace.ExternalBinding) (string, error) {
	home, err := githubSyncHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "bindings", b.Key()+".json"), nil
}

// readGithubSyncClaim accepts only canonical Issue URLs for display and routing.
func readGithubSyncClaim(path string) (string, error) {
	url, _, err := githubsync.ReadClaim(path)
	if err != nil {
		return "", err
	}
	issue, err := githubsync.ParseIssueURL(url)
	if err != nil || issue.URL() != url {
		return "", errors.New("the GitHub Issue claim has an invalid URL")
	}
	return url, nil
}

func (c workspaceCommand) githubSyncExternalBinding(ctx context.Context) (workspace.NamedRuntime, workspace.ExternalBinding, error) {
	if !c.source.Builtin || c.topology.ExternalRoot != "" {
		return c.externalBinding(ctx)
	}
	rt, err := c.namedCaller(ctx)
	if err != nil {
		return rt, workspace.ExternalBinding{}, err
	}
	node := c.topology.InterfaceNode
	if node == "" || node != c.caller.Caller.Role {
		return rt, workspace.ExternalBinding{}, errors.New("github-sync requires the verified interface pane")
	}
	return rt, embeddedGithubSyncBinding(c.mail.Store.StateRoot, c.caller.Root, rt.Name(), node), nil
}

func embeddedGithubSyncBinding(stateRoot, root, session, node string) workspace.ExternalBinding {
	b := workspace.ExternalBinding{Workspace: root, Session: session, Node: node, GitHub: true}
	// Derive the private channel directory from the native identity, before
	// adding its path to the binding key used by the Issue claim and mail.
	b.Root = filepath.Join(filepath.Dir(stateRoot), "panepals-github-sync", b.Key())
	return b
}

// githubSyncChannel adapts the verified external channel to the pass.
type githubSyncChannel struct {
	c  workspaceCommand
	rt workspace.NamedRuntime
	b  workspace.ExternalBinding
}

func (g githubSyncChannel) Deliver(ctx context.Context, name string, text []byte) (bool, error) {
	var wrote bool
	err := retryWorkspaceAdmission(ctx, func() (bool, error) {
		var err error
		wrote, err = g.c.mail.DeliverExternalInput(ctx, g.rt, g.b, name, text)
		return !wrote, err
	})
	return wrote, err
}

// Intake is the same scan as channel-sync, repeated while more items remain.
func (g githubSyncChannel) Intake(ctx context.Context) error {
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
		if !result.More {
			return nil
		}
	}
	return errors.New("channel intake still has more items; run github-sync again")
}

func (g githubSyncChannel) Reports(ctx context.Context) ([]githubsync.Report, error) {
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
		out = append(out, githubsync.Report{ID: report.ID, Body: report.Body, SourceFile: report.SourceFile, Fresh: report.Fresh, FreshIssue: report.FreshIssue, CreatedAt: report.CreatedAt})
	}
	return out, nil
}

// RunWorkspaceGithubSync performs one bounded pass for one Issue and exits.
// A rate limit or GitHub outage prints one line to stderr and exits 0; only
// real errors return an error. A pass that changed nothing prints nothing.
func RunWorkspaceGithubSync(args []string) error {
	f := newWorkspaceFlags("github-sync")
	source, err := f.source(args)
	if err != nil {
		return fmt.Errorf("github-sync accepts one ISSUE_URL in the verified interface pane (daemon: panepals daemon -- github-sync ISSUE_URL); do not pass --to: %w", err)
	}
	if f.fs.NArg() != 1 {
		return errors.New("github-sync requires exactly one ISSUE_URL; run in the verified interface pane as: panepals github-sync https://github.com/OWNER/REPO/issues/NUMBER (daemon: panepals daemon -- github-sync ISSUE_URL); no --to flag")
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
	result, err := githubsync.Run(ctx, githubsync.Options{
		Issue: issue, StatePath: statePath, BindingPath: bindingPath, Client: githubsync.GhClient{},
		Channel: githubSyncChannel{c: c, rt: rt, b: b}, Stderr: os.Stderr,
	})
	if err != nil {
		return err
	}
	if result.Delivered > 0 || result.Posted > 0 {
		return json.NewEncoder(os.Stdout).Encode(map[string]int{"delivered": result.Delivered, "posted": result.Posted})
	}
	return nil
}
