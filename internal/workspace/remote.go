package workspace

import (
	"context"
	"errors"
	"os"
)

// RemoteRecipient names the virtual correspondent behind the configured
// external binding. It exists only for the verified interface node.
const RemoteRecipient = "remote"

const (
	remoteMessageState = "message"
	remoteReplyState   = "reply"
)

// remoteConversation reports whether an outgoing external record is ordinary
// conversation. Such records never close or supersede a done, blocked or
// pending report.
func remoteConversation(state string) bool {
	return state == remoteMessageState || state == remoteReplyState
}

// remoteProjection is the exact text published to the external outbox for
// conversation. Keeping it in one function makes the projection a one-line
// change if a machine-readable header is ever needed.
func remoteProjection(msg Message) string { return msg.Body }

// SendRemote commits a fresh ordinary message to the external binding's
// virtual recipient and publishes its text to the outbox. It starts a new
// exchange and creates no reply obligation or notification.
func (m Mail) SendRemote(ctx context.Context, rt ExternalRuntime, b ExternalBinding, issueURL, body string) (Message, error) {
	return m.publishRemote(ctx, rt, b, "", issueURL, body, nil)
}

// ReplyRemote answers one claimed inbound message of this binding. The record
// keeps the claimed message ID and inbound file name for correlation.
func (m Mail) ReplyRemote(ctx context.Context, rt ExternalRuntime, b ExternalBinding, to, body string) (Message, error) {
	if to == "" {
		return Message{}, errors.New("remote reply requires one claimed message ID")
	}
	return m.publishRemote(ctx, rt, b, to, "", body, nil)
}

// SendRemoteReserved checks the active Issue while holding the verified workspace lock.
func (m Mail) SendRemoteReserved(ctx context.Context, rt ExternalRuntime, b ExternalBinding, issue func() (string, error), body string) (Message, error) {
	if issue == nil {
		return Message{}, errors.New("remote send requires an active Issue reservation")
	}
	return m.publishRemote(ctx, rt, b, "", "", body, issue)
}

func (b ExternalBinding) verifyRemoteSender(rt ExternalRuntime, s Snapshot) error {
	if b.Root == "" || b.Workspace != s.Root || b.Session != rt.Name() {
		return errors.New("external binding does not match the current runtime")
	}
	allowed := s.Caller.Role == b.Node
	for _, role := range b.Senders {
		allowed = allowed || role == s.Caller.Role
	}
	if !allowed {
		return errors.New("sender has no configured edge to the external interface")
	}
	if s.Caller.Role != b.Node {
		interfaceBound := false
		for _, binding := range s.Bindings {
			interfaceBound = interfaceBound || binding.Role == b.Node
		}
		if !interfaceBound {
			return errors.New("external interface is not bound in the verified session")
		}
	}
	return nil
}

func (m Mail) publishRemote(ctx context.Context, rt ExternalRuntime, b ExternalBinding, sourceID, issueURL, body string, reservedIssue func() (string, error)) (Message, error) {
	var result Message
	initial, err := rt.Snapshot(ctx)
	if err != nil {
		return result, err
	}
	if err = b.verifyRemoteSender(rt, initial); err != nil {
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
		if err := b.verifyRemoteSender(rt, s); err != nil {
			return err
		}
		if err := m.recover(ws); err != nil {
			return err
		}
		if reservedIssue != nil {
			issueURL, err = reservedIssue()
			if err != nil {
				return err
			}
		}
		x := &ExternalMessage{Binding: b.key(), Direction: "out", State: remoteMessageState, Filename: "remote.md", FreshIssue: issueURL}
		var replies []ReplyReference
		if sourceID != "" {
			sources, err := claimedReplySources(ws, s.Caller.Role, []string{sourceID})
			if err != nil {
				return err
			}
			source := sources[0]
			if source.External == nil || source.External.Direction != "in" || source.External.Binding != b.key() {
				return errors.New("reply source is not this external binding's claimed mail")
			}
			x.State, x.ExchangeID, x.Filename, x.SourceMessageID = remoteReplyState, source.External.ExchangeID, source.External.Filename, source.ID
			x.ParentIssue = source.External.ParentIssue
			if source.External.GitHub || source.External.Slack != "" {
				replies = replyReferences(sources)
			}
		}
		identity, err := newAvailableMailIdentity(ws)
		if err != nil {
			return err
		}
		if x.ExchangeID == "" {
			x.ExchangeID = identity.ID
		}
		result = Message{ID: identity.ID, From: s.Caller.Role, To: externalRole(b.key()), Replies: replies, External: x, CreatedAt: identity.CreatedAt, Body: body}
		if err := validateMessage(result); err != nil {
			return err
		}
		if sourceID != "" {
			// An exact rerun of the same reply is idempotent.
			reports, err := externalReports(ctx, ws, b)
			if err != nil {
				return err
			}
			for i := range reports {
				if sameExternalAction(reports[i], result) {
					result = reports[i]
					return nil
				}
			}
			result, err = resumeExternalDraft(ctx, ws, result)
			if err != nil {
				return err
			}
		}
		return m.begin(ws, mailTransaction{Version: 1, Kind: "send", Message: result, Body: body})
	})
	if err != nil {
		return result, err
	}
	if err := m.step("remote-committed"); err != nil {
		return result, err
	}
	outbox, err := privateDir(root, "outbox", false)
	if err != nil {
		return result, err
	}
	defer func() { _ = outbox.Close() }()
	return result, ensureExternalText(outbox, result.ID+".md", []byte(remoteProjection(result)))
}
