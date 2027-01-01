package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/messageid"
)

// ExternalBinding is provisioned locally, never by message text.
// Its persistent identity deliberately excludes replaceable tmux pane IDs.
type ExternalBinding struct {
	Root         string          `json:"root"`
	Workspace    string          `json:"workspace"`
	Session      string          `json:"session"`
	Node         string          `json:"node"`
	Destination  string          `json:"destination,omitempty"`
	GitHub       bool            `json:"github,omitempty"`
	SlackWebhook json.RawMessage `json:"slack_webhook,omitempty"`
	Senders      []string        `json:"-"`
}

type ExternalMessage struct {
	Binding         string `json:"binding"`
	Filename        string `json:"filename"`
	ExchangeID      string `json:"exchange_id"`
	Direction       string `json:"direction"`
	FreshIssue      string `json:"fresh_issue,omitempty"`
	ParentIssue     string `json:"parent_issue,omitempty"`
	Destination     string `json:"destination,omitempty"`
	HeartbeatDueAt  string `json:"heartbeat_due_at,omitempty"`
	GitHub          bool   `json:"github,omitempty"`
	State           string `json:"state,omitempty"`
	Scope           string `json:"scope,omitempty"`
	DecisionID      string `json:"decision_id,omitempty"`
	Choice          string `json:"choice,omitempty"`
	SourceMessageID string `json:"source_message_id,omitempty"`
}

type ExternalRuntime interface {
	Runtime
	Name() string
}

func externalHash(s string) string { sum := sha256.Sum256([]byte(s)); return fmt.Sprintf("%x", sum) }

func (b ExternalBinding) key() string {
	if b.Destination != "" {
		return externalHash(b.Root + "\x00" + b.Workspace + "\x00" + b.Session + "\x00" + b.Node + "\x00" + b.Destination)
	}
	return externalHash(b.Root + "\x00" + b.Workspace + "\x00" + b.Session + "\x00" + b.Node)
}

// Key is the binding's stable identity: the SHA-256 of its root, workspace,
// session and interface node. Local records that belong to one binding use it
// as their name.
func (b ExternalBinding) Key() string { return b.key() }

func externalRole(key string) string { return "external-" + key[:16] }
func hashString(s string) bool {
	raw, err := hex.DecodeString(s)
	return err == nil && len(raw) == 32 && strings.ToLower(s) == s
}

func validateExternalMessage(m Message) error {
	x := m.External
	if x == nil {
		return nil
	}
	if !hashString(x.Binding) || !externalFilename(x.Filename) || !messageID(x.ExchangeID) || m.FromSession != "" || m.ToSession != "" {
		return errors.New("invalid external message correlation")
	}
	if x.FreshIssue != "" && (x.Direction != "out" || x.State != remoteMessageState) {
		return errors.New("only fresh messages may carry an Issue destination")
	}
	if x.Destination != "" && (x.GitHub || x.Direction != "in" || x.DecisionID != "") {
		return errors.New("invalid external request")
	}
	if x.HeartbeatDueAt != "" && (x.Direction != "in" || x.Destination == "" || !validScheduledHeartbeat(x.Filename, x.HeartbeatDueAt)) {
		return errors.New("invalid scheduled heartbeat correlation")
	}
	if x.GitHub && (x.Direction != "in" || x.DecisionID != "") {
		return errors.New("GitHub mail must be an ordinary incoming request")
	}
	role := externalRole(x.Binding)
	switch x.Direction {
	case "in":
		if m.From != role || m.To == role || !m.NeedsReply || x.State != "" || x.SourceMessageID != "" {
			return ErrUnknown
		}
		if x.DecisionID != "" {
			if !messageID(x.DecisionID) || !hashString(x.Scope) || (x.Choice != "approve" && x.Choice != "decline") {
				return ErrUnknown
			}
		} else if x.Scope != "" || x.Choice != "" || x.ExchangeID != m.ID {
			return ErrUnknown
		}
	case "out":
		if m.To != role || m.From == role || m.NeedsReply || x.DecisionID != "" || x.Choice != "" {
			return ErrUnknown
		}
		if x.SourceMessageID != "" && !messageID(x.SourceMessageID) {
			return ErrUnknown
		}
		if _, timestamped := messageid.Timestamp(m.ID); timestamped && x.SourceMessageID == "" && x.State != remoteMessageState {
			return errors.New("timestamped external report lacks its exact source message")
		}
		switch x.State {
		case remoteMessageState, remoteReplyState:
			// A reply names its claimed source; a fresh message has none.
			if x.Scope != "" || (x.State == remoteReplyState) != (x.SourceMessageID != "") {
				return ErrUnknown
			}
		case "pending":
			if !hashString(x.Scope) {
				return ErrUnknown
			}
		default:
			if (x.State != "done" && x.State != "blocked") || x.Scope != "" {
				return ErrUnknown
			}
		}
	default:
		return ErrUnknown
	}
	return nil
}

func noticeSource(s Snapshot, m Message) bool {
	if m.External != nil && m.External.Direction == "in" {
		return validateExternalMessage(m) == nil && s.Caller.Role == m.To
	}
	if m.Kind == "heartbeat" && m.External == nil &&
		m.FromSession == "" && m.ToSession == "" && !m.NeedsReply &&
		m.ReplyTo == "" && m.FillsInputRequestID == "" {
		// Heartbeat is a logical sender. The proof was captured by the
		// verified send transaction; every notice step rechecks that caller.
		return m.noticeCaller.Owner.valid() && s.Caller == m.noticeCaller
	}
	return s.Caller.Role == m.From
}

func (b ExternalBinding) verify(rt ExternalRuntime, s Snapshot) error {
	if b.GitHub {
		return errors.New("retired Issue binding")
	}
	if b.Root == "" || b.Workspace != s.Root || b.Node != s.Caller.Role || b.Session != rt.Name() {
		return errors.New("external binding does not match the current interface runtime")
	}
	if _, err := Name(b.Workspace); err != nil {
		return err
	}
	for _, live := range s.Bindings {
		if live.Role == externalRole(b.key()) {
			return errors.New("external transport identity collides with a native role")
		}
	}
	return nil
}

type ExternalIntake struct {
	Filename     string        `json:"filename"`
	MessageID    string        `json:"message_id"`
	Notification *NoticeResult `json:"notification,omitempty"`
	message      Message
}
type ExternalPending struct {
	ExchangeID      string `json:"exchange_id"`
	DecisionID      string `json:"decision_id"`
	Scope           string `json:"scope"`
	ApproveFilename string `json:"approve_filename,omitempty"`
	DeclineFilename string `json:"decline_filename,omitempty"`
	AnswerMessageID string `json:"answer_message_id,omitempty"`
}
type ExternalSync struct {
	Reports   []ExternalReport  `json:"-"`
	Accepted  []ExternalIntake  `json:"accepted"`
	Published []string          `json:"published"`
	Pending   []ExternalPending `json:"pending"`
	More      bool              `json:"more"`
}

func (out *ExternalSync) keepReport(r ExternalReport) {
	at := sort.Search(len(out.Reports), func(i int) bool {
		other := out.Reports[i]
		return other.CreatedAt.After(r.CreatedAt) || other.CreatedAt.Equal(r.CreatedAt) && other.ID >= r.ID
	})
	if at >= 16 {
		return
	}
	if len(out.Reports) < 16 {
		out.Reports = append(out.Reports, ExternalReport{})
	}
	copy(out.Reports[at+1:], out.Reports[at:])
	out.Reports[at] = r
}

func externalReports(ctx context.Context, ws *os.Root, b ExternalBinding) ([]Message, error) {
	key := b.key()
	roles := append([]string{b.Node}, b.Senders...)
	seen := map[string]bool{}
	var reports []Message
	for _, role := range roles {
		if seen[role] {
			continue
		}
		seen[role] = true
		own, err := readSummaryBoxMatching(ctx, ws, role, "sent", func(m Message) bool {
			return m.External != nil && m.External.Binding == key && m.External.Direction == "out"
		})
		if err != nil {
			return nil, err
		}
		reports = append(reports, own...)
	}
	sort.Slice(reports, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, reports[i].CreatedAt)
		c, _ := time.Parse(time.RFC3339Nano, reports[j].CreatedAt)
		if a.Equal(c) {
			return reports[i].ID < reports[j].ID
		}
		return a.Before(c)
	})
	return reports, nil
}

// ExternalReportCommitted verifies an exact report in the durable sent box.
// A returned candidate ID alone does not prove that ReportExternal committed.
func (m Mail) ExternalReportCommitted(ctx context.Context, rt ExternalRuntime, b ExternalBinding, candidate Message) (bool, error) {
	if candidate.ID == "" || candidate.External == nil || candidate.External.Direction != "out" {
		return false, nil
	}
	committed := false
	err := m.Store.withView(ctx, rt, func(ws *os.Root, s Snapshot) error {
		if err := b.verify(rt, s); err != nil {
			return err
		}
		reports, err := externalReports(ctx, ws, b)
		if err != nil {
			return err
		}
		for _, report := range reports {
			if report.ID == candidate.ID && sameMessage(report, candidate) {
				committed = true
				break
			}
		}
		return nil
	})
	return committed, err
}

func latestExternal(reports []Message, exchange string) *Message {
	var latest *Message
	for i := range reports {
		// Conversation to `owner` never supersedes or closes a report.
		if reports[i].External.ExchangeID == exchange && !remoteConversation(reports[i].External.State) {
			latest = &reports[i]
		}
	}
	return latest
}

func decisionFilename(id, scope, choice string) string {
	return "answer--" + id + "--" + scope + "--" + choice + ".md"
}

func externalInput(ws *os.Root, b ExternalBinding, name, body string, reports []Message) (Message, error) {
	identity, err := newAvailableMailIdentity(ws)
	if err != nil {
		return Message{}, err
	}
	id := identity.ID
	x := &ExternalMessage{Binding: b.key(), Filename: name, ExchangeID: id, Direction: "in", Destination: b.Destination}
	if strings.HasPrefix(name, "answer--") {
		if b.Destination != "" {
			return Message{}, errors.New("cannot accept decisions via external mail")
		}
		parts := strings.Split(strings.TrimSuffix(name, ".md"), "--")
		if len(parts) != 4 || !messageID(parts[1]) || !hashString(parts[2]) || (parts[3] != "approve" && parts[3] != "decline") {
			return Message{}, errors.New("decision filename must identify one exact decision, scope and choice")
		}
		var decision *Message
		for i := range reports {
			if reports[i].ID == parts[1] {
				decision = &reports[i]
			}
		}
		if decision == nil || decision.External.State != "pending" || decision.External.Scope != parts[2] {
			return Message{}, errors.New("decision is unknown or scope changed")
		}
		latest := latestExternal(reports, decision.External.ExchangeID)
		if latest == nil || latest.ID != decision.ID {
			return Message{}, errors.New("decision is superseded or already terminal")
		}
		x.ExchangeID, x.DecisionID, x.Scope, x.Choice = decision.External.ExchangeID, decision.ID, parts[2], parts[3]
	}
	return Message{ID: id, From: externalRole(b.key()), To: b.Node, NeedsReply: true, InputRequestID: inputRequestID(id), CreatedAt: identity.CreatedAt, Body: body, GuidanceVersion: 5, External: x}, nil
}

// channelInputNames validates the complete channel box before intake effects.
// It retains at most one pass of attention plus a continuation candidate.
func channelInputNames(ctx context.Context, root *os.Root, eligible func(string) (bool, error)) ([]string, bool, error) {
	f, err := root.Open(".")
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	var names []string
	omitted := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		batch, readErr := f.ReadDir(128)
		for _, entry := range batch {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") {
				continue
			}
			if !externalFilename(name) {
				return nil, false, errors.New("invalid external filename")
			}
			if eligible != nil {
				keep, err := eligible(name)
				if err != nil {
					return nil, false, err
				}
				if !keep {
					continue
				}
			}
			at := sort.SearchStrings(names, name)
			if at >= 17 {
				omitted = true
				continue
			}
			names = append(names, "")
			copy(names[at+1:], names[at:])
			names[at] = name
			if len(names) > 17 {
				names = names[:17]
				omitted = true
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, false, readErr
		}
	}
	return names, omitted, nil
}

// An attempted notification has a durable no-replay reservation. Validate its
// receipt before treating an old read archive as consumed for the More budget.
func externalNoticeAttempted(ws *os.Root, id, recipient string) (bool, error) {
	runtime, err := privateDir(ws, "runtime", false)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = runtime.Close() }()
	notices, err := privateDir(runtime, "notices", false)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = notices.Close() }()
	var record noticeRecord
	err = readJSON(notices, id+".json", &record)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if record.Version != 1 || record.MessageID != id || record.Recipient.Role != recipient ||
		(record.Status != "unknown" && record.Status != "accepted") {
		return false, ErrUnknown
	}
	return true, nil
}

// SyncExternal scans the channel with fixed directory batches. A producer invokes
// it after atomic file publication and again on startup/reconnect.
func (m Mail) SyncExternal(ctx context.Context, rt ExternalRuntime, b ExternalBinding) (ExternalSync, error) {
	return m.syncExternal(ctx, rt, b, nil)
}

// SyncAdapter retains just one page of routable, outstanding deliveries.
// A nil filter is reserved for the one-shot filesystem protocol.
func (m Mail) SyncAdapter(ctx context.Context, rt ExternalRuntime, b ExternalBinding, route func(ExternalReport) bool) (ExternalSync, error) {
	if b.Destination == "" || len(b.Senders) != 0 || route == nil {
		return ExternalSync{}, ErrUnknown
	}
	return m.syncExternal(ctx, rt, b, route)
}

func (m Mail) syncExternal(ctx context.Context, rt ExternalRuntime, b ExternalBinding, route func(ExternalReport) bool) (ExternalSync, error) {
	out := ExternalSync{Accepted: []ExternalIntake{}, Published: []string{}, Pending: []ExternalPending{}}
	key := b.key()
	initial, err := rt.Snapshot(ctx)
	if err != nil {
		return out, err
	}
	if err = b.verify(rt, initial); err != nil {
		return out, err
	}
	if err := m.separateExternalRoot(b); err != nil {
		return out, err
	}
	root, lock, err := openExternalRoot(b)
	if err != nil {
		return out, err
	}
	err = func() error {
		defer func() { _ = lock.Close(); _ = root.Close() }()
		inbox, err := privateDir(root, "inbox", false)
		if err != nil {
			return err
		}
		defer func() { _ = inbox.Close() }()
		read, err := privateDir(root, "read", false)
		if err != nil {
			return err
		}
		defer func() { _ = read.Close() }()
		outbox, err := privateDir(root, "outbox", false)
		if err != nil {
			return err
		}
		defer func() { _ = outbox.Close() }()
		return m.Store.WithVerified(ctx, rt, func(ws *os.Root, s Snapshot) error {
			if err := b.verify(rt, s); err != nil {
				return err
			}
			if err := m.recover(ws); err != nil {
				return err
			}
			// Validate both complete name sets before publishing reports or accepting
			// any input. A malformed tail cannot cause a partial successful pass.
			inboxNames, inboxOmitted, err := channelInputNames(ctx, inbox, func(name string) (bool, error) {
				// Reserved shared entries from older runtimes have no verified
				// private publication. Leave them untouched and outside the page.
				return !reservedLocalInput(name), nil
			})
			if err != nil {
				return err
			}
			var localNames []string
			var localOmitted bool
			pending, err := privateDir(root, localPendingBox, false)
			if err == nil {
				defer func() { _ = pending.Close() }()
				localNames, localOmitted, err = channelInputNames(ctx, pending, nil)
				if err != nil {
					return err
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			var reports []Message
			if route == nil {
				reports, err = externalReports(ctx, ws, b)
			} else {
				err = walkExternalSummaryBox(ctx, ws, b.Node, "sent", func(msg Message) error {
					x := msg.External
					if x == nil || x.Binding != key || x.Direction != "out" {
						return nil
					}
					if err := projectExternalReport(root, outbox, b, msg.ID, []byte(externalReportText(msg))); err != nil {
						return err
					}
					report := ExternalReport{ID: msg.ID, Body: msg.Body, State: x.State, Fresh: x.State == remoteMessageState, SourceFile: x.Filename}
					if report.Fresh {
						report.adapterFresh = verifiedAdapterFresh(root, msg)
					} else if verifiedExternalReply(root, ws, b, msg) {
						report.scheduledReply = strings.HasPrefix(x.Filename, scheduledHeartbeatPrefix)
						report.localReply = strings.HasPrefix(x.Filename, "local-") && !report.scheduledReply
						report.mentionReply = strings.HasPrefix(x.Filename, "mention-")
					}
					if !route(report) {
						return nil
					}
					_, fileErr := outbox.Lstat(msg.ID + ".md")
					_, claimErr := outbox.Lstat("." + msg.ID + ".claim")
					if fileErr != nil && !errors.Is(fileErr, os.ErrNotExist) {
						return fileErr
					}
					if claimErr != nil && !errors.Is(claimErr, os.ErrNotExist) {
						return claimErr
					}
					// Both present means uncertain delivery. Only a claim means
					// interrupted cleanup after moving the original to sent.
					if (fileErr == nil) == (claimErr == nil) {
						return nil
					}
					created, err := time.Parse(time.RFC3339Nano, msg.CreatedAt)
					if err != nil {
						return err
					}
					report.CreatedAt = created
					out.keepReport(report)
					return nil
				})
			}
			if err != nil {
				return err
			}
			// Keep only identity and digest facts. History bodies are validated while
			// streaming and reloaded only for selected inputs that need attention.
			answered := map[string]string{}
			acceptedByName := map[string]externalInputFact{}
			var omitted bool
			err = walkExternalSummaryBox(ctx, ws, externalRole(key), "sent", func(input Message) error {
				if input.External == nil || input.External.Binding != key || input.External.Direction != "in" {
					return nil
				}
				fact := externalInputFact{ID: input.ID, Filename: input.External.Filename, BodyDigest: sha256.Sum256([]byte(input.Body))}
				nameKey := strings.ToLower(fact.Filename)
				if route != nil && !slices.ContainsFunc(inboxNames, func(n string) bool { return strings.EqualFold(n, fact.Filename) }) {
					attempted, err := externalNoticeAttempted(ws, input.ID, b.Node)
					if err != nil || attempted {
						return err
					}
					if claimed, openErr := openOwnBox(ws, b.Node, "read"); openErr == nil {
						_, claimErr := claimed.Lstat(input.ID + ".md")
						_ = claimed.Close()
						if claimErr == nil {
							return nil
						}
						if !errors.Is(claimErr, os.ErrNotExist) {
							return claimErr
						}
					} else if !errors.Is(openErr, os.ErrNotExist) {
						return openErr
					}
					if _, err = read.Lstat(fact.Filename); errors.Is(err, os.ErrNotExist) {
						return nil
					} else if err != nil {
						return err
					}
					if len(acceptedByName) >= len(inboxNames)+17 {
						omitted = true
						return nil
					}
				}
				if prior, exists := acceptedByName[nameKey]; exists && prior.ID != fact.ID {
					return errors.New("multiple transport identities for one external input")
				}
				acceptedByName[nameKey] = fact
				if input.External.DecisionID != "" {
					answered[input.External.DecisionID] = input.ID
				}
				return nil
			})
			if err != nil {
				return err
			}
			// A historical read archive is actionable only when it still needs its
			// first notification. Validate each archive before skipping it, then
			// retain only the earliest 17 actionable names for this pass.
			readNames, readOmitted, err := channelInputNames(ctx, read, func(name string) (bool, error) {
				prior, found := acceptedByName[strings.ToLower(name)]
				if !found && (route != nil || reservedLocalInput(name)) {
					return false, nil
				}
				if !found || prior.Filename != name {
					return false, errors.New("external read archive has no durable accepted mail; restore mail state rather than replay it")
				}
				raw, err := externalText(read, name)
				if err != nil {
					return false, err
				}
				if len(raw) > 32*1024 {
					return false, errors.New("external input exceeds 32768 bytes")
				}
				if prior.BodyDigest != sha256.Sum256(raw) {
					return false, errors.New("external identity reused with changed payload")
				}
				claimed, err := openOwnBox(ws, b.Node, "read")
				if err == nil {
					_, checkErr := claimed.Lstat(prior.ID + ".md")
					_ = claimed.Close()
					if checkErr == nil {
						_, err := claimedReplySources(ws, b.Node, []string{prior.ID})
						return false, err
					}
					if !errors.Is(checkErr, os.ErrNotExist) {
						return false, checkErr
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					return false, err
				}
				attempted, err := externalNoticeAttempted(ws, prior.ID, b.Node)
				return !attempted, err
			})
			if err != nil {
				return err
			}
			for _, report := range reports {
				raw := []byte(externalReportText(report))
				if err := projectExternalReport(root, outbox, b, report.ID, raw); err != nil {
					return err
				}
				out.Published = append(out.Published, report.ID)
				if latest := latestExternal(reports, report.External.ExchangeID); latest != nil && latest.ID == report.ID && report.External.State == "pending" {
					pending := ExternalPending{ExchangeID: report.External.ExchangeID, DecisionID: report.ID, Scope: report.External.Scope, AnswerMessageID: answered[report.ID]}
					if pending.AnswerMessageID == "" {
						pending.ApproveFilename = decisionFilename(report.ID, report.External.Scope, "approve")
						pending.DeclineFilename = decisionFilename(report.ID, report.External.Scope, "decline")
					}
					out.Pending = append(out.Pending, pending)
				}
			}
			// Interleave the bounded pages so no busy inbox can suppress a
			// different source or the accepted-but-not-notified recovery lane.
			// Keep ordinary-only fresh priority, including names beyond the
			// scan window. Interleaving is needed when private work competes.
			recoveryOffset := 0
			if len(localNames) == 0 {
				recoveryOffset = len(inboxNames)
				if inboxOmitted {
					readNames = nil
				}
			}
			sources := []struct {
				box    *os.Root
				names  []string
				fresh  bool
				local  bool
				offset int
			}{{pending, localNames, true, true, 0}, {inbox, inboxNames, true, false, 0}, {read, readNames, false, false, recoveryOffset}}
			seenAttention := map[string]bool{}
			processed := 0
			for row := range max(len(localNames), len(inboxNames), recoveryOffset+len(readNames)) {
				for _, source := range sources {
					index := row - source.offset
					if index < 0 || index >= len(source.names) {
						continue
					}
					if processed == 16 {
						out.More = true
						return nil
					}
					if err := ctx.Err(); err != nil {
						return err
					}
					processed++
					box, name := source.box, source.names[index]
					var msg Message
					var raw []byte
					if source.local {
						msg, err = m.acceptLocalExternal(ctx, ws, root, pending, read, b, name)
						if err == nil && route != nil {
							// Report selection ran before this publication acquired retained proof.
							out.More = true
						}
						raw = []byte(msg.Body)
					} else {
						raw, err = externalText(box, name)
						if err == nil {
							if len(raw) > 32*1024 {
								return errors.New("external input exceeds 32768 bytes")
							}
							msg, err = m.acceptExternal(ctx, ws, s, b, name, string(raw), reports, acceptedByName, source.fresh)
						}
					}
					if err != nil {
						return err
					}
					acceptedByName[strings.ToLower(name)] = externalInputFact{ID: msg.ID, Filename: name, BodyDigest: sha256.Sum256(raw)}
					if msg.External.DecisionID != "" {
						for i := range out.Pending {
							if out.Pending[i].DecisionID == msg.External.DecisionID {
								out.Pending[i].AnswerMessageID = msg.ID
								out.Pending[i].ApproveFilename = ""
								out.Pending[i].DeclineFilename = ""
							}
						}
					}
					if source.fresh && !source.local {
						if err := m.step("external-accepted"); err != nil {
							return err
						}
						if err := ensureExternalText(read, name, raw); err != nil {
							return err
						}
						if err := m.step("external-archived"); err != nil {
							return err
						}
						current, err := externalText(inbox, name)
						if err != nil || string(current) != string(raw) {
							return errors.New("external published input changed before archival; preserve and reconcile the conflicting file")
						}
						if err := inbox.Remove(name); err != nil {
							return err
						}
						if err := syncDirectory(inbox); err != nil {
							return err
						}
					}
					// A claimed message never needs another input notification.
					claimed, err := openOwnBox(ws, b.Node, "read")
					if err == nil {
						_, checkErr := claimed.Lstat(msg.ID + ".md")
						_ = claimed.Close()
						if checkErr == nil {
							if _, err := claimedReplySources(ws, b.Node, []string{msg.ID}); err != nil {
								return err
							}
							continue
						}
						if !errors.Is(checkErr, os.ErrNotExist) {
							return checkErr
						}
					} else if !errors.Is(err, os.ErrNotExist) {
						return err
					}
					// An already accepted duplicate can reappear in fresh INBOX.
					// Its durable notification reservation still prevents replay.
					attempted, err := externalNoticeAttempted(ws, msg.ID, b.Node)
					if err != nil {
						return err
					}
					if attempted {
						continue
					}
					if seenAttention[msg.ID] {
						continue
					}
					if len(out.Accepted) >= 16 {
						out.More = true
						return nil
					}
					out.Accepted = append(out.Accepted, ExternalIntake{Filename: name, MessageID: msg.ID, message: msg})
					seenAttention[msg.ID] = true
				}
			}
			out.More = out.More || localOmitted || inboxOmitted || readOmitted || omitted
			return nil
		})
	}()
	if err != nil {
		return out, err
	}
	// The same per-message attempt reservation and no-replay receipts as agent mail.
	for i := range out.Accepted {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		notice := m.Store.NotifyCommittedAfterCommit(ctx, rt, rt, out.Accepted[i].message)
		out.Accepted[i].Notification = &notice
	}
	return out, nil
}

type externalInputFact struct {
	ID         string
	Filename   string
	BodyDigest [32]byte
}

// walkExternalSummaryBox validates the whole box while retaining no messages.
func walkExternalSummaryBox(ctx context.Context, ws *os.Root, role, box string, visit func(Message) error) error {
	var visitErr error
	_, err := readSummaryBoxMatching(ctx, ws, role, box, func(item Message) bool {
		if visitErr == nil {
			visitErr = visit(item)
		}
		return false
	})
	if err != nil {
		return err
	}
	return visitErr
}

func (m Mail) acceptExternal(ctx context.Context, ws *os.Root, s Snapshot, b ExternalBinding, name, body string, reports []Message, accepted map[string]externalInputFact, published bool) (Message, error) {
	if fact, found := accepted[strings.ToLower(name)]; found {
		if fact.Filename != name || fact.BodyDigest != sha256.Sum256([]byte(body)) {
			return Message{}, errors.New("external identity reused with changed payload")
		}
		// The random transport ID is indexed from validated sent history.
		// Reopen only this selected message, then verify its complete identity.
		sent, err := openOwnBox(ws, externalRole(b.key()), "sent")
		if err != nil {
			return Message{}, err
		}
		prior, readErr := readMessage(sent, fact.ID+".md")
		_ = sent.Close()
		if readErr != nil {
			return Message{}, readErr
		}
		if prior.ID != fact.ID || prior.External == nil || prior.External.Binding != b.key() || prior.External.Direction != "in" || prior.External.Filename != name || prior.External.ParentIssue != "" || prior.Body != body {
			return Message{}, errors.New("external identity reused with changed payload")
		}
		return prior, nil
	}
	if !published {
		return Message{}, errors.New("external read archive has no durable accepted mail; restore mail state rather than replay it")
	}
	if reservedLocalInput(name) {
		return Message{}, errors.New("shared inbox cannot publish reserved local input")
	}
	msg, err := externalInput(ws, b, name, body, reports)
	if err != nil {
		return Message{}, err
	}
	if msg.External.DecisionID != "" {
		previous, err := readSummaryBoxMatching(ctx, ws, msg.From, "sent", func(item Message) bool {
			return item.External != nil && item.External.Binding == b.key() && item.External.DecisionID == msg.External.DecisionID
		})
		if err != nil {
			return Message{}, err
		}
		if len(previous) != 0 {
			return Message{}, errors.New("decision already answered; conflicting or repeated choice has no effect")
		}
	}
	if err := m.addMessageContext(ctx, s, &msg); err != nil {
		return Message{}, err
	}
	if err := validateMessage(msg); err != nil {
		return Message{}, err
	}
	msg, err = resumeExternalDraft(ctx, ws, msg)
	if err != nil {
		return Message{}, err
	}
	return msg, m.begin(ws, mailTransaction{Version: 1, Kind: "send", Message: msg, Body: body})
}

// Logical correlation, rather than a filename assignment registry, retains the
// original random ID across retries and the draft-before-intent crash boundary.
func findExternalIdentity(ctx context.Context, ws *os.Root, role, box string, matches func(Message) bool) (Message, bool, error) {
	messages, err := readSummaryBoxMatching(ctx, ws, role, box, matches)
	if err != nil {
		return Message{}, false, err
	}
	var prior Message
	found := false
	for _, item := range messages {
		if !matches(item) {
			continue
		}
		if found {
			return Message{}, false, errors.New("multiple transport identities for one external action")
		}
		prior, found = item, true
	}
	return prior, found, nil
}

func sameExternalAction(prior, candidate Message) bool {
	a, b := prior.External, candidate.External
	if a == nil || b == nil || a.Binding != b.Binding || a.Direction != b.Direction {
		return false
	}
	if b.Direction == "in" {
		return strings.EqualFold(a.Filename, b.Filename)
	}
	if a.SourceMessageID == "" {
		legacy := "m-" + externalHash(b.Binding + "\x00" + b.SourceMessageID + "\x00" + b.State + "\x00" + b.Scope + "\x00" + candidate.Body)[:32]
		return prior.ID == legacy
	}
	return a.SourceMessageID == b.SourceMessageID && a.State == b.State && a.Scope == b.Scope && prior.Body == candidate.Body
}

func resumeExternalDraft(ctx context.Context, ws *os.Root, candidate Message) (Message, error) {
	prior, found, err := findExternalIdentity(ctx, ws, candidate.From, "draft", func(item Message) bool { return sameExternalAction(item, candidate) })
	if err != nil {
		return Message{}, err
	}
	if !found {
		return candidate, nil
	}
	if candidate.External.Direction == "in" && candidate.External.ExchangeID == candidate.ID {
		candidate.External.ExchangeID = prior.ID
	}
	if candidate.External.Direction == "out" && prior.External.SourceMessageID == "" {
		candidate.External.SourceMessageID = ""
	}
	candidate.ID, candidate.InputRequestID = prior.ID, prior.InputRequestID
	candidate.CreatedAt, candidate.Context = prior.CreatedAt, prior.Context
	candidate.GuidanceVersion = prior.GuidanceVersion
	if !sameMessage(candidate, prior) {
		return Message{}, errors.New("external staged identity conflicts with the retried action")
	}
	return prior, nil
}

func externalReportText(msg Message) string {
	x := msg.External
	if remoteConversation(x.State) {
		return remoteProjection(msg)
	}
	text := fmt.Sprintf("# %s\n\nExchange: %s\nReport: %s\nState: %s\n\n%s", x.State, x.ExchangeID, msg.ID, x.State, msg.Body)
	if x.State == "pending" {
		text += fmt.Sprintf("\n\nScope SHA256: %s\nPublish your reason as plain text in exactly one of these inbox files:\n- %s\n- %s\n", x.Scope, decisionFilename(msg.ID, x.Scope, "approve"), decisionFilename(msg.ID, x.Scope, "decline"))
	}
	return text
}

// ReportExternal requires a POP receipt and the active configured binding.
// It records an ordinary durable outgoing mail before publishing its projection.
func (m Mail) ReportExternal(ctx context.Context, rt ExternalRuntime, b ExternalBinding, to, state, scope, body string) (Message, error) {
	var result Message
	initial, err := rt.Snapshot(ctx)
	if err != nil {
		return result, err
	}
	if err = b.verify(rt, initial); err != nil {
		return result, err
	}
	if err := m.separateExternalRoot(b); err != nil {
		return result, err
	}
	root, lock, err := openExternalRoot(b)
	if err != nil {
		return result, err
	}
	defer func() { _ = lock.Close(); _ = root.Close() }()
	err = m.Store.WithVerified(ctx, rt, func(ws *os.Root, s Snapshot) error {
		if err := b.verify(rt, s); err != nil {
			return err
		}
		if err := m.recover(ws); err != nil {
			return err
		}
		sources, err := claimedReplySources(ws, b.Node, []string{to})
		if err != nil {
			return err
		}
		source := sources[0]
		if source.External == nil || source.External.Direction != "in" || source.External.Binding != b.key() {
			return errors.New("report source is not this external binding's claimed mail")
		}
		x := &ExternalMessage{Binding: b.key(), Direction: "out", ExchangeID: source.External.ExchangeID, State: state, Scope: scope, Filename: source.External.Filename, SourceMessageID: source.ID, ParentIssue: source.External.ParentIssue}
		identity, err := newAvailableMailIdentity(ws)
		if err != nil {
			return err
		}
		result = Message{ID: identity.ID, From: b.Node, To: source.From, External: x, CreatedAt: identity.CreatedAt, Body: body}
		if state != "pending" {
			result.Replies, err = externalTerminalReferences(ctx, ws, b, x.ExchangeID)
			if err != nil {
				return err
			}
		}
		if err := validateMessage(result); err != nil {
			return err
		}
		reports, err := externalReports(ctx, ws, b)
		if err != nil {
			return err
		}
		var previous *Message
		for i := range reports {
			if sameExternalAction(reports[i], result) {
				if previous != nil {
					return errors.New("multiple transport identities for one external report")
				}
				previous = &reports[i]
			}
		}
		if previous != nil {
			result = *previous
			return nil
		}
		if source.External.DecisionID != "" {
			latest := latestExternal(reports, x.ExchangeID)
			if latest == nil || latest.ID != source.External.DecisionID {
				return errors.New("answer refers to a superseded decision; no result may be applied to the newer action")
			}
		}
		if latest := latestExternal(reports, x.ExchangeID); latest != nil && (latest.External.State == "done" || latest.External.State == "blocked") {
			return errors.New("external exchange is already terminal")
		}
		result, err = resumeExternalDraft(ctx, ws, result)
		if err != nil {
			return err
		}
		return m.begin(ws, mailTransaction{Version: 1, Kind: "send", Message: result, Body: body})
	})
	if err != nil {
		return result, err
	}
	if err := m.step("external-report-committed"); err != nil {
		return result, err
	}
	outbox, err := privateDir(root, "outbox", false)
	if err != nil {
		return result, err
	}
	defer func() { _ = outbox.Close() }()
	return result, projectExternalReport(root, outbox, b, result.ID, []byte(externalReportText(result)))
}

// Completion answers every already-claimed transport obligation in this exact
// exchange, including superseded answers, without treating them as authority.
// Unclaimed mail must still pass POP/full-read handling before a terminal result.
func externalTerminalReferences(ctx context.Context, ws *os.Root, b ExternalBinding, exchange string) ([]ReplyReference, error) {
	key := b.key()
	incoming, err := readSummaryBoxMatching(ctx, ws, b.Node, "inbox", func(msg Message) bool {
		return msg.External != nil && msg.External.Binding == key && msg.External.ExchangeID == exchange
	})
	if err != nil {
		return nil, err
	}
	for _, msg := range incoming {
		if msg.External != nil && msg.External.Binding == b.key() && msg.External.ExchangeID == exchange {
			return nil, errors.New("external exchange has unread mail; POP and read it before reporting a terminal result")
		}
	}
	read, err := readSummaryBoxMatching(ctx, ws, b.Node, "read", func(msg Message) bool {
		return msg.External != nil && msg.External.Binding == key && msg.External.Direction == "in" && msg.External.ExchangeID == exchange
	})
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, msg := range read {
		if msg.External != nil && msg.External.Binding == b.key() && msg.External.Direction == "in" && msg.External.ExchangeID == exchange {
			ids = append(ids, msg.ID)
		}
	}
	sort.Strings(ids)
	sources, err := claimedReplySources(ws, b.Node, ids)
	if err != nil {
		return nil, err
	}
	foundOriginal := false
	for _, msg := range sources {
		if msg.ID == exchange {
			foundOriginal = true
		}
	}
	if !foundOriginal {
		return nil, errors.New("external terminal result lacks the original claimed request")
	}
	return replyReferences(sources), nil
}

func (m Mail) separateExternalRoot(b ExternalBinding) error {
	if b.Destination != "" && (b.Root == filepath.Join(m.Store.StateRoot, "external") || b.Root == AdapterRoot(m.Store.StateRoot, b.Session)) {
		return nil
	}
	for _, pair := range [][2]string{{m.Store.StateRoot, b.Root}, {b.Root, m.Store.StateRoot}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err != nil {
			return err
		}
		if rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New("external mailbox and internal PanePals state roots must be separate")
		}
	}
	return nil
}

// AdapterRoot preserves the original binding's identity and receipts.
// New sessions have independent destinations beneath the reserved root.
func AdapterRoot(state, session string) string {
	root := filepath.Join(state, "external")
	if dir, err := os.OpenRoot(root); err == nil {
		defer func() { _ = dir.Close() }()
		var b ExternalBinding
		if readJSON(dir, "binding.json", &b) == nil && b.Session == session {
			return root
		}
	}
	return filepath.Join(root, externalHash(session))
}
