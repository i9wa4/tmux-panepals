package workspace

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// ExternalReport is one retained interface report for a bridge to publish.
// SourceFile is the channel file name of the claimed request it answers; it is
// empty for a report without one.
type ExternalReport struct {
	FreshIssue  string
	ParentIssue string
	ID          string
	State       string
	Body        string
	SourceFile  string
	// Fresh is a message sent to the virtual recipient that answers no claimed
	// request. CreatedAt is its commit time.
	Fresh     bool
	CreatedAt time.Time
}

func externalInputIssue(root *os.Root, b ExternalBinding, name string) (string, error) {
	if !b.GitHub {
		attributions, err := privateDir(root, "issue-map", false)
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		defer func() { _ = attributions.Close() }()
		if _, err := attributions.Lstat(name); err == nil {
			return "", errors.New("GitHub-attributed input requires sync-gh-issue intake")
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return "", nil
	}
	attributions, err := privateDir(root, "issue-map", false)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = attributions.Close() }()
	raw, err := externalText(attributions, name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	issue := string(raw)
	if strings.TrimSpace(issue) != issue || !strings.HasPrefix(issue, "https://github.com/") {
		return "", errors.New("invalid GitHub Issue attribution")
	}
	return issue, nil
}

func externalReplySource(root *os.Root, b ExternalBinding, name string) (string, error) {
	if !b.GitHub {
		return "", nil
	}
	routes, err := privateDir(root, "reply-map", false)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = routes.Close() }()
	raw, err := externalText(routes, name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !messageID(string(raw)) {
		return "", errors.New("invalid GitHub reply source")
	}
	return string(raw), nil
}

// DeliverExternalInput publishes one complete request text into the binding's
// external inbox under the channel's write rules and root lock. It reports
// whether it wrote the file. A name that was already delivered (still in
// inbox/, or archived in read/) is left alone, so a repeat or an edited source
// text is never delivered twice. Callers still run intake afterwards.
func (m Mail) DeliverExternalInput(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte) (bool, error) {
	return m.deliverExternalInput(ctx, rt, b, name, text, "", "")
}

// DeliverExternalInputForIssue records the original Issue before publishing a
// GitHub comment. The record remains when the reservation moves to an Issue.
func (m Mail) DeliverExternalInputForIssue(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte, issue string) (bool, error) {
	if !b.GitHub || issue == "" || strings.TrimSpace(issue) != issue || !strings.HasPrefix(issue, "https://github.com/") {
		return false, errors.New("invalid GitHub Issue attribution")
	}
	return m.deliverExternalInput(ctx, rt, b, name, text, issue, "")
}

// DeliverExternalReplyForIssue pins a GitHub comment to a confirmed native
// outgoing message before its inbox file becomes visible to intake.
func (m Mail) DeliverExternalReplyForIssue(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte, issue, sourceID string) (bool, error) {
	if !b.GitHub || issue == "" || !messageID(sourceID) {
		return false, errors.New("invalid GitHub reply attribution")
	}
	return m.deliverExternalInput(ctx, rt, b, name, text, issue, sourceID)
}

func (m Mail) deliverExternalInput(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte, issue, sourceID string) (bool, error) {
	if !externalFilename(name) || !strings.HasSuffix(name, ".md") {
		return false, errors.New("invalid external filename")
	}
	if len(text) < 1 || len(text) > 32*1024 || !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0 {
		return false, errors.New("external input must be 1..32768 UTF-8 bytes without NUL")
	}
	initial, err := rt.Snapshot(ctx)
	if err != nil {
		return false, err
	}
	if err := b.verify(rt, initial); err != nil {
		return false, err
	}
	if err := m.separateExternalRoot(b); err != nil {
		return false, err
	}
	root, lock, err := openExternalRoot(b)
	if err != nil {
		return false, err
	}
	defer func() { _ = lock.Close(); _ = root.Close() }()
	priorSource, err := externalReplySource(root, b, name)
	if err != nil || (priorSource != "" && priorSource != sourceID) {
		return false, errors.New("GitHub reply source changed")
	}
	read, err := privateDir(root, "read", false)
	if err != nil {
		return false, err
	}
	defer func() { _ = read.Close() }()
	if issue != "" {
		prior, err := externalInputIssue(root, b, name)
		if err != nil {
			return false, err
		}
		if prior != "" && prior != issue {
			return false, errors.New("GitHub comment is already attributed to another Issue")
		}
	}
	if _, err := read.Lstat(name); err == nil {
		if priorSource != sourceID {
			return false, errors.New("existing GitHub comment has a different reply source")
		}
		if issue != "" {
			prior, err := externalInputIssue(root, b, name)
			if err != nil || prior == "" {
				return false, errors.New("existing GitHub comment has no confirmed Issue attribution")
			}
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	inbox, err := privateDir(root, "inbox", false)
	if err != nil {
		return false, err
	}
	defer func() { _ = inbox.Close() }()
	if _, err := inbox.Lstat(name); err == nil {
		if priorSource != sourceID {
			return false, errors.New("existing GitHub comment has a different reply source")
		}
		if issue != "" {
			prior, err := externalInputIssue(root, b, name)
			if err != nil || prior == "" {
				return false, errors.New("existing GitHub comment has no confirmed Issue attribution")
			}
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if issue != "" {
		attributions, err := privateDir(root, "issue-map", true)
		if err != nil {
			return false, err
		}
		defer func() { _ = attributions.Close() }()
		if err := ensureExternalText(attributions, name, []byte(issue)); err != nil {
			return false, err
		}
		if sourceID != "" {
			routes, err := privateDir(root, "reply-map", true)
			if err != nil {
				return false, err
			}
			defer func() { _ = routes.Close() }()
			if err := ensureExternalText(routes, name, []byte(sourceID)); err != nil {
				return false, err
			}
		}
	}
	if err := ensureExternalText(inbox, name, text); err != nil {
		return false, err
	}
	return true, nil
}

// ExternalReports lists the binding's retained reports, oldest first, through
// the verified mail store rather than the exported outbox files.
func (m Mail) ExternalReports(ctx context.Context, rt ExternalRuntime, b ExternalBinding) ([]ExternalReport, error) {
	var out []ExternalReport
	err := m.Store.WithVerified(ctx, rt, func(ws *os.Root, s Snapshot) error {
		if err := b.verify(rt, s); err != nil {
			return err
		}
		if err := m.recover(ws); err != nil {
			return err
		}
		reports, err := externalReports(ctx, ws, b)
		if err != nil {
			return err
		}
		for _, report := range reports {
			created, _ := time.Parse(time.RFC3339Nano, report.CreatedAt)
			out = append(out, ExternalReport{
				ID: report.ID, State: report.External.State, Body: report.Body, SourceFile: report.External.Filename,
				Fresh: report.External.State == remoteMessageState, FreshIssue: report.External.FreshIssue, ParentIssue: report.External.ParentIssue, CreatedAt: created,
			})
		}
		return nil
	})
	return out, err
}
