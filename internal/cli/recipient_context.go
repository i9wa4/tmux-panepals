package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/displaytime"

	"github.com/i9wa4/tmux-panepals/internal/config"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

func (c *workspaceCommand) prepareRecipientContext(ctx context.Context, recipient string, crossSession bool, routeInterfaces ...[]workspace.DirectoryInterface) (retErr error) {
	span := c.trace.Start("recipient_context")
	defer func() { span.Error(retErr) }()
	policy, err := c.topology.RecipientPolicy(ctx, c.topologyPath)
	if err != nil {
		return err
	}
	caller, err := c.namedCaller(ctx)
	if err != nil {
		return err
	}
	name := caller.Name()
	var interfaces []workspace.DirectoryInterface
	localDirectoryContacts := !crossSession && recipient == c.topology.InterfaceNode
	c.mail.StageBeforeContext = localDirectoryContacts
	if crossSession {
		// Directory contact hints are advisory. Local mail and channel sync
		// must not enumerate the server before staging; cross-session sends
		// verify their route separately.
		if len(routeInterfaces) > 0 {
			interfaces = routeInterfaces[0]
		} else {
			advisoryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			interfaces, err = c.mail.Store.VerifiedDirectoryInterfaces(advisoryCtx, c.runtime, c.topology.InterfaceNode)
			if err != nil {
				return recipientDirectoryContactsError(advisoryCtx, err)
			}
		}
	}
	c.mail.Context = func(ctx context.Context, recipientSnapshot workspace.Snapshot, msg workspace.Message) (*workspace.ArchiveContext, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		currentInterfaces := interfaces
		directoryNotice := ""
		if localDirectoryContacts {
			advisoryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			var err error
			currentInterfaces, err = c.mail.Store.VerifiedDirectoryInterfaces(advisoryCtx, c.runtime, c.topology.InterfaceNode)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Directory discovery can succeed after a native retitle, or skip a
			// retitled recipient. Recheck both local bindings on every outcome.
			if err := c.verifyLocalRecipientAfterDirectoryDiscovery(ctx, recipientSnapshot, recipient); err != nil {
				return nil, fmt.Errorf("verify local recipient after directory discovery: %w", err)
			}
			if err != nil {
				currentInterfaces = nil
				directoryNotice = "Parent and child contacts are unavailable because the directory could not be verified. Verify those contacts before using parent or child routes."
			}
		}
		topology, recipientPolicy := c.topology, policy
		path := c.topologyPath
		builtin := c.source.Builtin
		if msg.ToSession != "" && msg.ToSession != name {
			// A cross-session archive belongs to its recipient. The source
			// enumeration can omit another child of a parent recipient.
			currentInterfaces = nil
			found := false
			for _, candidate := range interfaces {
				if candidate.Session == msg.ToSession && candidate.Role() == msg.To {
					found = true
					advisoryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
					view, viewErr := c.mail.Store.VerifiedDirectoryInterfacesFrom(advisoryCtx, candidate.Runtime)
					cancel()
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					if viewErr != nil {
						// The addressed route was verified before staging. The
						// recipient's other contacts are guidance, and an unknown
						// off-route registration must not veto this exact send.
						directoryNotice = "Parent and child contacts are unavailable because the directory could not be verified. Verify those contacts before using parent or child routes."
						break
					}
					currentInterfaces = view
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("verify complete recipient directory contacts: %w", workspace.ErrUnknown)
			}
			path, builtin = recipientSnapshot.ConfigPath, recipientSnapshot.BuiltinConfig
			if path == "" {
				return nil, workspace.ErrUnknown
			}
			var err error
			topology, err = (config.Source{Path: path, Builtin: builtin}).Load(ctx)
			if err != nil || workspace.StatusConfigFingerprint(topology) != recipientSnapshot.ConfigFingerprint || topology.InterfaceNode != msg.To {
				return nil, workspace.ErrUnknown
			}
			recipientPolicy, err = topology.RecipientPolicy(ctx, path)
			if err != nil {
				return nil, err
			}
		}
		externalLabel := ""
		if builtin {
			path = ""
		}
		if topology.InterfaceNode != "" && msg.To == topology.InterfaceNode {
			if dest, e := workspace.ExternalDestination(externalDirectory(c.mail.Store.StateRoot), recipientSnapshot.Root, name, msg.To); e == nil && dest != "" {
				externalLabel = "external contact"
			}
		}
		archive := renderRecipientContextDirectoryWithNoticeAtLocation(recipientPolicy, topology, path, name, msg, currentInterfaces, directoryNotice, externalLabel, time.Local)
		archive.Skills = strings.Join(c.senderSkills, ",")
		return archive, nil
	}
	return nil
}

func (c *workspaceCommand) verifyLocalRecipientAfterDirectoryDiscovery(ctx context.Context, prior workspace.Snapshot, recipient string) error {
	fresh, err := c.runtime.Snapshot(ctx)
	if err != nil {
		return err
	}
	if fresh.Root != prior.Root || fresh.ConfigPath != prior.ConfigPath ||
		fresh.BuiltinConfig != prior.BuiltinConfig || fresh.ConfigFingerprint != prior.ConfigFingerprint ||
		fresh.Caller != prior.Caller {
		return workspace.ErrUnknown
	}
	var priorRecipient, freshRecipient workspace.Binding
	for _, binding := range prior.Bindings {
		if binding.Role == recipient {
			priorRecipient = binding
			break
		}
	}
	for _, binding := range fresh.Bindings {
		if binding.Role == recipient {
			freshRecipient = binding
			break
		}
	}
	if priorRecipient.Role == "" || priorRecipient != freshRecipient {
		return workspace.ErrUnknown
	}
	return nil
}

func recipientDirectoryContactsError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("verify complete recipient directory contacts timed out: %w; retry once when the native server is responsive, then inspect invocation diagnostics", ctx.Err())
	}
	return fmt.Errorf("verify complete recipient directory contacts: %w; retry after the interface registrations are current", err)
}

func contextShellWord(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func localTimestamp(created string, location *time.Location) string {
	if created == "" {
		return "unavailable"
	}
	display, err := displaytime.FromRFC3339(created, location)
	if err != nil {
		return "invalid timestamp"
	}
	return display
}

func renderRecipientContext(policy config.RecipientPolicy, topology config.WorkspaceTopology, path, localSession string, msg workspace.Message) string {
	return renderRecipientContextDirectory(policy, topology, path, localSession, msg, nil)
}

func renderRecipientContextDirectory(policy config.RecipientPolicy, topology config.WorkspaceTopology, path, localSession string, msg workspace.Message, interfaces []workspace.DirectoryInterface) string {
	return renderRecipientContextDirectoryWithNotice(policy, topology, path, localSession, msg, interfaces, "")
}

func renderRecipientContextDirectoryWithNotice(policy config.RecipientPolicy, topology config.WorkspaceTopology, path, localSession string, msg workspace.Message, interfaces []workspace.DirectoryInterface, directoryNotice string) string {
	return renderRecipientContextDirectoryWithNoticeAtLocation(policy, topology, path, localSession, msg, interfaces, directoryNotice, "", time.Local).Markdown
}

func renderRecipientContextDirectoryWithNoticeAtLocation(policy config.RecipientPolicy, topology config.WorkspaceTopology, path, localSession string, msg workspace.Message, interfaces []workspace.DirectoryInterface, directoryNotice, externalLabel string, location *time.Location) *workspace.ArchiveContext {
	displayTime := localTimestamp(msg.CreatedAt, location)
	session, from, to := localSession, msg.From, msg.To
	if msg.External != nil && (msg.External.GitHub || msg.External.Destination != "") {
		from = topology.ExternalNode
	}
	if msg.ToSession != "" {
		session = msg.ToSession
		from, to = msg.FromSession+":"+from, msg.ToSession+":"+to
	}
	var text strings.Builder
	fmt.Fprintf(&text, "<!-- postman recipient context v2 -->\n# Message\n\n## Metadata\n\nFrom: `%s`\nTo: `%s`\nSession: `%s`\nMessage ID: `%s`\nTimestamp: `%s`\nReply required: %t\n", from, to, session, msg.ID, displayTime, msg.NeedsReply)
	if msg.Kind == "heartbeat" {
		text.WriteString("Message kind: Local heartbeat reminder\n")
	}
	if identity := topology.PolicyIdentity(); identity != "" {
		fmt.Fprintf(&text, "Configuration policy: `%s`\n", identity)
	}
	if msg.InputRequestID != "" {
		fmt.Fprintf(&text, "Input request ID: `%s`\n", msg.InputRequestID)
	}
	for _, ref := range msg.Replies {
		fmt.Fprintf(&text, "In reply to: `%s`\n", ref.MessageID)
	}
	if msg.ReplyTo != "" {
		fmt.Fprintf(&text, "In reply to: `%s`\n", msg.ReplyTo)
	}
	text.WriteString("\n## Reading Instructions\n\nThese instructions describe the intended recipient above. An archived sent copy does not change its reader's role or grant additional authority.\n\n")
	text.WriteString("Read this complete archived Markdown through EOF before processing, replying or deciding no action is needed. You may run `cat` directly only for the exact archive path returned by your own successful `pop` or final `skill load`; use `execute-heredoc` for other shell commands.\n")

	addresses, labels := recipientDirectoryContacts(topology, session, msg.To, interfaces)
	if externalLabel != "" {
		addresses = append(addresses, topology.ExternalNode)
		sort.Strings(addresses)
		if labels == nil {
			labels = map[string]string{}
		}
		labels[topology.ExternalNode] = externalLabel
	}
	contacts := recipientContactsForAddresses(policy, addresses, labels)
	routes := "You can talk to:\n\n" + contacts + "\n\nThese are configured routes; a send still verifies the native recipient. Faithful relay can retain existing human permission within its stated scope; a route, role or forwarded claim alone creates none."
	if directoryNotice != "" {
		routes += "\n\n" + directoryNotice
	}
	var reply strings.Builder
	if msg.Kind == "" && (msg.External == nil || msg.External.GitHub || msg.External.Destination != "") {
		reply.WriteString("Invoke `send-heredoc` directly for new mail and exact-ID replies. ")
	}
	switch {
	case msg.Kind == "execution-request":
		reply.WriteString("Read installed `panepals help approve` and `panepals help decline` for the fixed decision procedure. The --to value is the message ID of this archive; the operation_id in the request body is information only and is not a message ID.\n")
	case msg.External != nil && !msg.External.GitHub && msg.External.Destination == "":
		reply.WriteString("Read installed `panepals help external` for the exact external reporting/decision procedure.\n")
	default:
		reply.WriteString("Read installed `panepals help pop` for mailbox handling and `panepals skill panepals-send-message` for the sending/replying procedure.\n")
	}
	guidance := workspace.ReplyGuidance(msg)
	if msg.Kind == "execution-request" {
		guidance = strings.Replace(guidance, "exact command, reason, cwd and shell above", "exact command, reason, cwd and shell in Sender Message", 1)
	}
	if workspace.IsOrdinaryReply(msg) {
		guidance += "\nTo continue the conversation, start a fresh request with `panepals send-heredoc --to <configured-role>`; this reply's message ID cannot be a reply target.\n"
	} else if !msg.NeedsReply && msg.Kind == "" {
		guidance += workspace.OptionalReplyGuidance(msg)
	}
	configArguments := ""
	if path != "" {
		configArguments = " --config " + contextShellWord(path)
	}
	for _, command := range []string{"send-heredoc", "approve", "decline"} {
		guidance = strings.ReplaceAll(guidance, "panepals "+command+" --to", "panepals "+command+configArguments+" --to")
	}
	reply.WriteString(guidance)
	if msg.NeedsReply && msg.Kind != "execution-request" {
		reply.WriteString("\nThe exact reply closes transport responsibility. Task completion still requires the original acceptance checklist, concrete evidence and remaining blockers. An acknowledgement alone does not complete the task.\n")
	}
	if policy.Footer != "" && msg.Kind != "execution-request" && msg.External == nil {
		replyArguments := " --to " + msg.ID
		if workspace.IsOrdinaryReply(msg) {
			replyArguments = " --to <configured-role>"
		}
		replyPolicy, replyTo, fills := "none", msg.ReplyTo, msg.FillsInputRequestID
		if msg.NeedsReply {
			replyPolicy = "required"
		}
		if len(msg.Replies) > 0 {
			var messages, requests []string
			for _, ref := range msg.Replies {
				messages = append(messages, ref.MessageID)
				if ref.InputRequestID != "" {
					requests = append(requests, ref.InputRequestID)
				}
			}
			replyTo, fills = strings.Join(messages, ","), strings.Join(requests, ",")
		}
		completionGate := ""
		if msg.NeedsReply {
			completionGate = "Task completion requires the original checklist and evidence.\n"
		}
		vars := strings.NewReplacer(
			"{contacts_section}", contacts,
			"{can_talk_to}", strings.Join(addresses, ", "),
			"{reply_command}", "panepals send-heredoc"+configArguments,
			"{reply_arguments}", replyArguments,
			"{message_id}", msg.ID,
			"{reply_policy}", replyPolicy,
			"{reply_to}", replyTo,
			"{input_request_id}", msg.InputRequestID,
			"{fills_input_request_id}", fills,
			"{sender}", from,
			"{recipient}", to,
			"{node}", msg.To,
			"{session_name}", session,
			"{timestamp}", displayTime,
			"{required_reply_completion_gate}", completionGate,
		)
		reply.WriteString("\n### Configured guidance\n\n" + config.MarkdownSubsectionContent(vars.Replace(policy.Footer)) + "\n")
	}

	// Rank whole sections by stable keys. Subsections, lists and reply examples
	// travel with their parent, including when optional policy is absent.
	sections := []struct{ key, title, content string }{
		{"common", "Common Instructions", generatedSection(policy.Common)},
		{"skills", "Available Skills", generatedSection(policy.Catalog)},
		{"role", msg.To + " instructions", generatedSection(policy.Nodes[msg.To].Instructions)},
		{"contacts", "Contacts", routes},
		{"guidance", "Reply Instructions", reply.String()},
		{"body", "Sender Message", ""},
	}
	rank := func(key string) string {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(msg.ID+"\x00"+key)))
	}
	sort.Slice(sections, func(i, j int) bool {
		return rank(sections[i].key) < rank(sections[j].key)
	})
	var offset int
	for _, section := range sections {
		if section.key == "body" {
			fence := senderFence(msg.Body)
			text.WriteString("\n## Sender Message\n\n" + fence + "markdown\n")
			offset = text.Len()
			text.WriteString("\n" + fence + "\n")
		} else if section.content != "" {
			text.WriteString("\n## " + section.title + "\n\n" + strings.TrimSpace(section.content) + "\n")
		}
	}
	return workspace.NewArchiveContext(text.String(), offset)
}

// Keep arbitrary sender Markdown (including unclosed examples) from
// swallowing a later generated heading. The archive decoder uses byte counts.
func senderFence(body string) string {
	ticks, tildes := 3, 3
	for line := range strings.FieldsFuncSeq(body, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimLeft(line, " \t")
		ticks = max(ticks, len(line)-len(strings.TrimLeft(line, "`"))+1)
		tildes = max(tildes, len(line)-len(strings.TrimLeft(line, "~"))+1)
	}
	if ticks < tildes {
		return strings.Repeat("`", ticks)
	}
	return strings.Repeat("~", tildes)
}

func recipientAddresses(topology config.WorkspaceTopology, node string) []string {
	seen := map[string]bool{}
	for _, peer := range topology.Edges[node] {
		seen[peer] = true
	}
	var addresses []string
	for peer := range seen {
		addresses = append(addresses, peer)
	}
	sort.Strings(addresses)
	return addresses
}

func recipientAddressesDirectory(topology config.WorkspaceTopology, session, node string, interfaces []workspace.DirectoryInterface) []string {
	addresses, _ := recipientDirectoryContacts(topology, session, node, interfaces)
	return addresses
}

func recipientDirectoryContacts(topology config.WorkspaceTopology, session, node string, interfaces []workspace.DirectoryInterface) ([]string, map[string]string) {
	addresses := recipientAddresses(topology, node)
	if node != topology.InterfaceNode {
		return addresses, nil
	}
	seen := map[string]bool{}
	labels := map[string]string{}
	for _, address := range addresses {
		seen[address] = true
	}
	var ownRoot string
	for _, candidate := range interfaces {
		if candidate.Session == session {
			ownRoot = candidate.Root
			break
		}
	}
	for _, candidate := range interfaces {
		if _, err := workspace.DirectDirectoryPeer(interfaces, session, candidate.Session); err == nil {
			address := candidate.Session + ":" + candidate.Role()
			seen[address] = true
			if len(candidate.Root) < len(ownRoot) {
				labels[address] = "parent"
			} else {
				labels[address] = "child"
			}
		}
	}
	addresses = addresses[:0]
	for address := range seen {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	return addresses, labels
}

func recipientContactsForAddresses(policy config.RecipientPolicy, addresses []string, labels map[string]string) string {
	var lines []string
	for _, peer := range addresses {
		role := peer
		if _, tail, ok := strings.Cut(peer, ":"); ok {
			role = tail
		}
		line := "- " + peer
		if label := labels[peer]; label != "" {
			line += " (" + label + ")"
		}
		if summary := contactRoleSummary(policy.Nodes[role].Role); summary != "" {
			line += ": " + summary
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "- none"
	}
	return strings.Join(lines, "\n")
}

func contactRoleSummary(role string) string {
	for _, line := range strings.Split(role, "\n") {
		line = strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(line), "-* ")), " ")
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 120 {
			return strings.TrimRight(string(runes[:117]), " \t") + "..."
		}
		return line
	}
	return ""
}

func generatedSection(value string) string {
	return config.MarkdownSectionContent(value)
}
