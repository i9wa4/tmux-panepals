package workspace

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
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
	Fresh          bool
	CreatedAt      time.Time
	localReply     bool
	scheduledReply bool
	mentionReply   bool
	adapterFresh   bool
}

// VerifiedLocalReply is computed from an exact claimed input and private publication.
func (r ExternalReport) VerifiedLocalReply() bool { return r.localReply }

func (r ExternalReport) VerifiedScheduledReply() bool { return r.scheduledReply }

func (r ExternalReport) VerifiedMentionReply() bool { return r.mentionReply }

func (r ExternalReport) VerifiedFreshAdapterMessage() bool { return r.adapterFresh }

// DeliverExternalInput publishes one complete request text into the binding's
// external inbox under the channel's write rules and root lock. It reports
// whether it wrote the file. A name that was already delivered (still in
// inbox/, or archived in read/) is left alone, so a repeat or an edited source
// text is never delivered twice. Callers still run intake afterwards.
func (m Mail) DeliverExternalInput(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte) (bool, error) {
	if !externalFilename(name) || !strings.HasSuffix(name, ".md") || reservedLocalInput(name) {
		return false, errors.New("invalid external filename")
	}
	if !validExternalBody(text) {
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
	read, err := privateDir(root, "read", false)
	if err != nil {
		return false, err
	}
	defer func() { _ = read.Close() }()
	if _, err := read.Lstat(name); err == nil {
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
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := ensureExternalText(inbox, name, text); err != nil {
		return false, err
	}
	return true, nil
}

const (
	localPendingBox  = "local-inbox"
	localRetainedBox = "local-read"
)

func reservedLocalInput(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "local-") || strings.HasPrefix(name, "mention-")
}

func validExternalBody(text []byte) bool {
	return len(text) >= 1 && len(text) <= 32*1024 && utf8.Valid(text) && bytes.IndexByte(text, 0) < 0
}

// DeliverLocalExternalInput publishes the complete allocated message privately.
// Named input cannot choose a local source name or write this artifact.
func (m Mail) DeliverLocalExternalInput(ctx context.Context, rt ExternalRuntime, b ExternalBinding, text []byte) (bool, error) {
	return m.deliverVerifiedExternalInput(ctx, rt, b, "local-"+rand.Text()+".md", text, false, "")
}

// ErrSlackMentionArchiveLimit indicates a verified event cannot fit the native archive.
var ErrSlackMentionArchiveLimit = errors.New("Slack mention exceeds the native archive limit") //nolint:staticcheck // Slack is a proper name.

// ErrScheduledHeartbeatArchiveLimit is returned only when size validation
// rejects a scheduled heartbeat before a publication stage exists.
var ErrScheduledHeartbeatArchiveLimit = errors.New("scheduled heartbeat exceeds the native archive limit")

// DeliverSlackMentionInput is called only by the verified adapter queue worker.
func (m Mail) DeliverSlackMentionInput(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte) (bool, error) {
	if !externalFilename(name) || !strings.HasPrefix(name, "mention-") || !strings.HasSuffix(name, ".md") {
		return false, errors.New("invalid Slack mention input filename")
	}
	return m.deliverVerifiedExternalInput(ctx, rt, b, name, text, true, "")
}

const scheduledHeartbeatPrefix = "local-heartbeat-"

// ErrLocalPublicationConflict means exact deterministic recovery cannot
// establish custody. The scheduler holds the capture for inspection.
var ErrLocalPublicationConflict = errors.New("local publication custody conflict")

func validScheduledHeartbeat(name, due string) bool {
	when, err := time.Parse(time.RFC3339Nano, due)
	if err != nil {
		return false
	}
	fixed := scheduledHeartbeatPrefix + strings.ReplaceAll(when.UTC().Format("20060102T150405.000000000Z"), ".", "-") + "-"
	token, prefix := strings.CutPrefix(name, fixed)
	token, suffix := strings.CutSuffix(token, ".md")
	return prefix && suffix && len(token) == 26 && strings.Trim(token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

// DeliverScheduledHeartbeat is for the verified adapter publisher. The
// occurrence identity comes from its private handoff, never a named request.
func (m Mail) DeliverScheduledHeartbeat(ctx context.Context, rt ExternalRuntime, b ExternalBinding, occurrence, due string, text []byte) (bool, error) {
	name := scheduledHeartbeatPrefix + strings.ReplaceAll(occurrence, ".", "-") + ".md"
	if !validScheduledHeartbeat(name, due) {
		return false, errors.New("invalid scheduled heartbeat occurrence")
	}
	return m.deliverVerifiedExternalInput(ctx, rt, b, name, text, true, due)
}

func (m Mail) deliverVerifiedExternalInput(ctx context.Context, rt ExternalRuntime, b ExternalBinding, name string, text []byte, retryable bool, heartbeatDue string) (bool, error) {
	if b.Destination == "" || !validExternalBody(text) {
		return false, errors.New("local external input requires a bound destination and 1..32768 UTF-8 bytes without NUL")
	}
	destination, err := ExternalDestination(b.Root, b.Workspace, b.Session, b.Node)
	if err != nil || destination != b.Destination {
		return false, errors.New("local external input requires an existing matching destination")
	}
	if err := m.separateExternalRoot(b); err != nil {
		return false, err
	}
	root, lock, err := openExternalRoot(b)
	if err != nil {
		return false, err
	}
	defer func() { _ = lock.Close(); _ = root.Close() }()
	published := false
	err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, s Snapshot) error {
		if err := b.verify(rt, s); err != nil {
			return err
		}
		if err := m.recover(ws); err != nil {
			return err
		}
		if retryable {
			found, err := m.previousVerifiedExternalInput(ctx, root, b, name, text, heartbeatDue)
			if err != nil || found {
				return err
			}
		}
		msg, err := externalInput(ws, b, name, string(text), nil)
		if err != nil {
			return err
		}
		msg.External.HeartbeatDueAt = heartbeatDue
		msg.slackMentionAdmission = strings.HasPrefix(name, "mention-")
		err = m.addMessageContext(ctx, s, &msg)
		msg.slackMentionAdmission = false
		if err == nil {
			err = validateMessage(msg)
		}
		if err != nil {
			if retryable && (errors.Is(err, errMailDurableRecordLimit) || errors.Is(err, errMailArchiveLimit)) {
				if heartbeatDue != "" {
					return ErrScheduledHeartbeatArchiveLimit
				}
				return ErrSlackMentionArchiveLimit
			}
			return err
		}
		for _, dir := range []string{"inbox", "read", localPendingBox, localRetainedBox} {
			if err := rejectLocalAlias(ctx, root, dir, name); err != nil {
				return err
			}
		}
		for _, box := range []string{"draft", "sent"} {
			_, found, err := findExternalIdentity(ctx, ws, msg.From, box, func(prior Message) bool {
				return sameExternalAction(prior, msg)
			})
			if err != nil {
				return err
			}
			if found {
				return fmt.Errorf("%w: local external input filename is already allocated", ErrLocalPublicationConflict)
			}
		}
		pending, err := privateDir(root, localPendingBox, true)
		if err != nil {
			return err
		}
		defer func() { _ = pending.Close() }()
		if err := syncDirectory(root); err != nil {
			return err
		}
		stageName := "." + name
		stage, err := writeLocalStage(pending, stageName, msg)
		if stage != nil {
			defer func() { _ = stage.Close() }()
		}
		if err == nil {
			err = errors.Join(stage.Sync(), syncDirectory(pending))
		}
		if err == nil {
			err = m.step("local-external-staged")
		}
		if err == nil {
			published, err = m.finishLocalPublication(pending, name, stage)
		}
		if err != nil && !retryable && !published && stage != nil && localStageMatches(pending, stageName, stage) {
			err = errors.Join(err, pending.Remove(stageName), syncDirectory(pending))
		}
		return err
	})
	return published, err
}

func writeLocalStage(pending *os.Root, name string, msg Message) (*os.File, error) {
	data, err := encodeMessage(msg)
	if err != nil {
		return nil, err
	}
	f, err := pending.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	return f, err
}

func localStageMatches(pending *os.Root, name string, stage *os.File) bool {
	info, err := stage.Stat()
	current, pathErr := pending.Lstat(name)
	if err != nil || pathErr != nil || !privateInfo(info, false) || !os.SameFile(info, current) {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}

func (m Mail) finishLocalPublication(pending *os.Root, name string, stage *os.File) (bool, error) {
	if err := stage.Sync(); err != nil {
		return false, err
	}
	if !localStageMatches(pending, "."+name, stage) {
		return false, fmt.Errorf("%w: local publication stage changed", ErrLocalPublicationConflict)
	}
	info, err := stage.Stat()
	if err != nil {
		return false, err
	}
	if err := pending.Link("."+name, name); err != nil {
		return false, err
	}
	published, err := pending.Lstat(name)
	if err != nil || !os.SameFile(info, published) {
		return true, fmt.Errorf("%w: local publication did not link the verified stage", ErrLocalPublicationConflict)
	}
	if err := m.step("local-external-linked"); err != nil {
		return true, err
	}
	return true, recoverLocalStagingLink(pending, name)
}

func (m Mail) previousVerifiedExternalInput(ctx context.Context, root *os.Root, b ExternalBinding, name string, text []byte, heartbeatDue string) (bool, error) {
	for _, dirname := range []string{localRetainedBox, localPendingBox} {
		box, err := privateDir(root, dirname, false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if dirname == localPendingBox {
			if err := recoverLocalStagingLink(box, name); err != nil && !errors.Is(err, os.ErrNotExist) {
				_ = box.Close()
				return false, err
			}
		}
		msg, err := localPublication(box, b, name)
		preLink := errors.Is(err, os.ErrNotExist) && dirname == localPendingBox
		var stage *os.File
		if preLink {
			stage, err = box.OpenFile("."+name, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
			if err == nil {
				defer func() { _ = stage.Close() }()
				msg, err = readMessageFile(stage)
				if err == nil {
					msg, err = validateLocalPublication(msg, b, name)
				}
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			_ = box.Close()
			continue
		}
		if err != nil || msg.Body != string(text) || msg.External.HeartbeatDueAt != heartbeatDue {
			_ = box.Close()
			return false, fmt.Errorf("%w: local retry conflicts with the private publication", ErrLocalPublicationConflict)
		}
		if preLink {
			for _, other := range []string{"inbox", "read", localRetainedBox, localPendingBox} {
				if err = rejectLocalAlias(ctx, root, other, name); err != nil {
					_ = box.Close()
					return false, err
				}
			}
			_, err = m.finishLocalPublication(box, name, stage)
		}
		if err == nil {
			err = syncDirectory(box)
		}
		_ = box.Close()
		return err == nil, err
	}
	return false, nil
}

func rejectLocalAlias(ctx context.Context, root *os.Root, box, name string) error {
	dir, err := privateDir(root, box, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := f.ReadDir(128)
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), name) {
				return fmt.Errorf("%w: conflicting local external input filename", ErrLocalPublicationConflict)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func localPublication(box *os.Root, b ExternalBinding, name string) (Message, error) {
	return readLocalPublication(box, b, name, name)
}

func readLocalPublication(box *os.Root, b ExternalBinding, path, name string) (Message, error) {
	if !reservedLocalInput(name) || !externalFilename(name) {
		return Message{}, ErrUnknown
	}
	msg, err := readMessage(box, path)
	if err != nil {
		return Message{}, err
	}
	return validateLocalPublication(msg, b, name)
}

func validateLocalPublication(msg Message, b ExternalBinding, name string) (Message, error) {
	x := msg.External
	if x == nil || x.Filename != name || x.Direction != "in" || x.Binding != b.key() ||
		x.Destination != b.Destination || b.Destination == "" || x.GitHub || x.DecisionID != "" ||
		x.ExchangeID != msg.ID || msg.From != externalRole(b.key()) || msg.To != b.Node ||
		!msg.NeedsReply || !validExternalBody([]byte(msg.Body)) {
		return Message{}, ErrUnknown
	}
	return msg, nil
}

func recoverLocalStagingLink(pending *os.Root, name string) error {
	// A crash between no-clobber publication and staging cleanup can leave
	// two links. Remove only the matching, private staging link.
	info, err := pending.Lstat(name)
	if err != nil {
		return err
	}
	if stageInfo, stageErr := pending.Lstat("." + name); stageErr == nil {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 ||
			stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 2 || !os.SameFile(info, stageInfo) {
			return fmt.Errorf("%w: local publication has conflicting staging file", ErrLocalPublicationConflict)
		}
		if err := syncDirectory(pending); err != nil {
			return err
		}
		if err := pending.Remove("." + name); err != nil {
			return err
		}
		if err := syncDirectory(pending); err != nil {
			return err
		}
	} else if !errors.Is(stageErr, os.ErrNotExist) {
		return stageErr
	}
	return nil
}

// acceptLocalExternal recovers only the exact Message from the published file.
func (m Mail) acceptLocalExternal(ctx context.Context, ws, root, pending, read *os.Root, b ExternalBinding, name string) (Message, error) {
	if err := recoverLocalStagingLink(pending, name); err != nil {
		return Message{}, err
	}
	msg, err := localPublication(pending, b, name)
	if err != nil {
		return Message{}, err
	}
	if err := rejectLocalAlias(ctx, root, "inbox", name); err != nil {
		return Message{}, err
	}
	sent, found, err := findExternalIdentity(ctx, ws, msg.From, "sent", func(prior Message) bool {
		return prior.ID == msg.ID || sameExternalAction(prior, msg)
	})
	if err != nil {
		return Message{}, err
	}
	if found && !sameMessage(sent, msg) {
		return Message{}, errors.New("local publication conflicts with committed mail")
	}
	retained, err := privateDir(root, localRetainedBox, true)
	if err != nil {
		return Message{}, err
	}
	defer func() { _ = retained.Close() }()
	if err := syncDirectory(root); err != nil {
		return Message{}, err
	}
	if err := rejectLocalAlias(ctx, root, localRetainedBox, name); err != nil {
		return Message{}, err
	}
	if !found {
		if err := rejectLocalAlias(ctx, root, "read", name); err != nil {
			return Message{}, err
		}
		draft, exists, err := findExternalIdentity(ctx, ws, msg.From, "draft", func(prior Message) bool {
			return prior.ID == msg.ID || sameExternalAction(prior, msg)
		})
		if err != nil {
			return Message{}, err
		}
		if exists && !sameMessage(draft, msg) {
			return Message{}, errors.New("local publication conflicts with native draft")
		}
		if err := m.begin(ws, mailTransaction{Version: 1, Kind: "send", Message: msg, Body: msg.Body}); err != nil {
			return Message{}, err
		}
	}
	if err := m.step("external-accepted"); err != nil {
		return Message{}, err
	}
	if err := ensureExternalText(read, name, []byte(msg.Body)); err != nil {
		return Message{}, err
	}
	// The external root lock serializes the existence check and move.
	if err := root.Rename(localPendingBox+"/"+name, localRetainedBox+"/"+name); err != nil {
		return Message{}, err
	}
	if err := errors.Join(syncDirectory(retained), syncDirectory(pending)); err != nil {
		return Message{}, err
	}
	return msg, m.step("external-archived")
}

// verifiedExternalReply correlates the exact claimed source with durable proof.
// Only a retained, committed native reply can acquire this internal route.
func verifiedExternalReply(root, ws *os.Root, b ExternalBinding, msg Message) bool {
	x := msg.External
	if x == nil || x.State != remoteReplyState || !reservedLocalInput(x.Filename) || x.SourceMessageID == "" {
		return false
	}
	sources, err := claimedReplySources(ws, b.Node, []string{x.SourceMessageID})
	if err != nil || len(sources) != 1 || !slices.Equal(msg.Replies, replyReferences(sources)) {
		return false
	}
	source := sources[0]
	if source.External == nil || source.External.Binding != b.key() || source.External.Destination != b.Destination ||
		source.External.ExchangeID != x.ExchangeID || source.External.Filename != x.Filename ||
		(strings.HasPrefix(x.Filename, scheduledHeartbeatPrefix) != (source.External.HeartbeatDueAt != "")) {
		return false
	}
	box, err := privateDir(root, localRetainedBox, false)
	if err != nil {
		return false
	}
	defer func() { _ = box.Close() }()
	proof, err := localPublication(box, b, x.Filename)
	if err != nil || !sameMessage(source, proof) {
		return false
	}
	sent, err := openOwnBox(ws, source.From, "sent")
	if err != nil {
		return false
	}
	defer func() { _ = sent.Close() }()
	committed, err := readMessage(sent, source.ID+".md")
	return err == nil && sameMessage(committed, source)
}

const adapterFreshBox = "adapter-fresh"

func recordAdapterFresh(root *os.Root, msg Message) error {
	box, err := privateDir(root, adapterFreshBox, true)
	if err != nil {
		return err
	}
	defer func() { _ = box.Close() }()
	if err := ensureMessage(box, msg); err != nil {
		return err
	}
	return syncDirectory(root)
}

func verifiedAdapterFresh(root *os.Root, msg Message) bool {
	box, err := privateDir(root, adapterFreshBox, false)
	if err != nil {
		return false
	}
	defer func() { _ = box.Close() }()
	record, err := readMessage(box, msg.ID+".md")
	return err == nil && sameMessage(record, msg)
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
