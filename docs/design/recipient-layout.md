# Recipient message layout

## 1. Why vary the order?

Agents have read only the tail of a claimed archive, starting at Sender Message.
That shortcut skips the recipient's role, available Skills and reply
obligations. A separate worktree incident showed that delivering the right Skill
description does not establish that the agent consulted it or verified the
chosen path. See
[partial reads](https://github.com/i9wa4/tmux-panepals/issues/1169) and
[worktree placement](https://github.com/i9wa4/tmux-panepals/issues/1190).

Varying the order removes the reliable shortcut of reading the last section.
It may also put instructions after a reader's stopping point. This is a
hypothesis about reader behavior. PanePals cannot infer comprehension from
a file read or guarantee Skill use by changing presentation.

## 2. What moves together?

Keep Metadata and Reading Instructions first so a reader encounters identity and
the full-read requirement immediately. Give each remaining responsibility an H2.
Keep lists, role contracts and reply examples with their parent. This resolves
the
[heading hierarchy question](https://github.com/i9wa4/tmux-panepals/issues/996)
without changing the configuration grammar. Source chapter numbers would suggest
an order that no longer applies.

Rank each present section by SHA256 of the message ID, a zero byte and the
section key. The keys include `common`, `skills`, `role`, `contacts`, `guidance`
and `body`. The sender text has no influence on the ordering. A retry or a
second reader sees the same saved layout. Shuffling at read time would give
different readers different evidence and require a separate viewer.

## 3. How do we preserve literal bytes?

A sender can include headings, delimiters or unfinished code examples. Use a
fence longer than matching line prefixes for display. Keep the opening and
closing fences in generated text. Never scan sender Markdown to extract it.

A v1 prefix can only place the body last. Context v2 records the insertion
offset in bytes. If the payload after the header is N bytes and the generated
context is C bytes, extract N minus C bytes starting at `body_offset`. Join
the surrounding bytes to recover the context. Hash the decimal offset, one
line feed and the recovered context. This binds the boundary to the context
even for an empty body. The digest checks consistency and grants no authority.

Keep the existing size limits and exact message and approval references. Upgrade
readers together before enabling v2 writers. Earlier binaries cannot decode v2
mail. Rolling back the layout must retain v2 decoding for saved mail and
in-flight recovery. See the
[archive contract](../../help/recipient-markdown.md).

## 4. How will we judge the change?

Compare fixed and varied order on the same tasks with the same wording,
headings, model and runtime. Include a worktree request, an approval and an
ordinary reply. Record whether the complete archive reached the agent,
whether it consulted the applicable Skill, and whether it verified the
result. For a worktree, check the actual path and the evidence the approver
used. Track missed obligations and extra reads by body position.

The automated checks cover layout, byte preservation and recovery. They cannot
measure the
[effect on Skill use](https://github.com/i9wa4/tmux-panepals/issues/1233). If
missed obligations increase or extra reads buy no improvement, keep the simpler
hierarchy and return to a fixed order.

## 5. TASK-209 proposal

The preceding sections describe the shipped layout. This proposal covers a
shorter archive and a pre-POP guidance step. The baseline is protected commit
[`3e64b40e`](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/docs/design/recipient-layout.md).
The examples below are design inputs for review.

### 5.1. Archive and reader responsibilities

- Generated HTML header and human Metadata. One versioned YAML frontmatter
  mapping. Routing, timestamp, reply obligation, policy and bundle fingerprints
  have one source.
- Common Instructions. Move general working principles to `stay-lazy`. Keep
  PanePals identity, authority, routing and read contracts in pre-POP guidance
  and enforcing CLI checks.
- Role and Contacts. Resolve the verified caller and configured routes during
  pre-POP. Show context-specific routing with the relevant action.
- Reading Instructions. POP provides the exact claimed path and the reader
  action through EOF. An incomplete read resumes the same archive.
- Available Skills. Keep applicable stable IDs in the archive. Pre-POP emits one
  complete required Skill at a time. Required names stay inline regardless of
  installation. Only positively verified absence permits an installation skip.
- Reply Instructions. Keep the exact operation for this archive and applicable
  source references.
- Sender Message. Keep sender bytes literal, including any comments, headings,
  fences and missing final newline.

Reject duplicate or unknown keys, aliases, multiple YAML documents, invalid
field combinations and oversized values. Parse only the leading bounded
frontmatter. Count the generated context and its insertion offset from the byte
after the closing delimiter and its line feed. Use the existing v2 digest over
decimal offset, line feed and the generated context with sender bytes removed.
The reader extracts the payload using the offset and length implied by the
context count. Fences and their enclosing line feeds are generated. Keep stable
section keys `skills`, `guidance` and `body`, ranked by the existing
SHA-256 of message ID, NUL and key. The digest checks assembly. The existing
verified caller, claims and typed correlations establish authority.
[Renderer](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/cli/recipient_context.go#L193)
and
[context decoder](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/mail.go#L184).

- Ordinary request. `kind: mail`, its input request identity and reply
  obligation. Guidance targets the original internal request by exact message
  ID.
- Ordinary reply. `kind: mail` with `replies[]` containing each exact message ID
  and applicable input request ID. The reply carries the original scope. An
  ordinary reply alone carries no execution decision.
- Execution request. `kind: execution-request`; retain the validated typed body,
  operation ID, reason, and exact approval route. Guidance names approve or
  decline for the claimed request.
- Execution decision. `kind: execution-decision`; retain typed payload and exact
  operation and reply correlation. Verify the decision against the waiting
  request and its authorized route.
- External. Include `external` only for bound traffic. Preserve binding,
  filename, exchange, direction, applicable configured destination, source
  reference and attribution, and the existing scope/decision/choice
  combinations. Distinguish local provisioning from configured remote routing.
  External feedback remains ordinary unless it satisfies existing typed
  acceptance. Local scoped external decisions use the existing external binding
  and decision fields. They do not satisfy a native execution waiter, which
  requires its own typed correlation.

Use the existing message, execution and external validators as the migration
baseline. Historic single reply references remain readable in their original
encoding. Read legacy and YAML archives before enabling a shared YAML writer.
Keep saved archives byte-identical through upgrade or rollback. Retain decoding
for any format already written when rolling the writer back.
[Mail](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/mail.go#L184),
[replies](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/replies.go#L62),
[execution](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/execution.go#L27),
[decision acceptance](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/execution.go#L293),
[external binding](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/external.go#L21)
and
[external acceptance](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/external.go#L689).

### 5.2. Claim-first pre-POP and path publication

Shipped POP selects a message and may require `skill load` before giving
the path. Shipped POP has no sender option, and internal Claim provides
exact-ID selection. Shipped Skill loading skips eligible absent builtin
defaults and holds unavailable configured or sender-selected packages. The
proposed flow below skips a positively verified absent package even when
required.

Pre-POP reserves one exact message under the verified caller binding.
Resolve the proposed `--from` value to a canonical sender on a verified
route before mutating the inbox. Match eligible unread mail against that
canonical sender. Bind the resolved filter, caller, effective placement and
policy snapshot to the exact reservation. Preserve that placement for the
held archive across configuration changes. A caller, receipt, filter or
binding mismatch leaves selection and cursor unchanged.

1. Under the existing claim lock, recover the exact active hold from the
   durable claim and receipt before considering new unread mail. The receipt
   must identify the active hold even when the inbox move succeeded and
   presentation state was never recorded. Recover or block that same hold
   before admitting a new one. Zero unread leaves the hold intact. No hold
   and no eligible unread item returns empty without creating a claim.
2. Emit one configured movable H2 at a time. Divide oversized output into
   bounded pieces or return blocked with the hold intact. Bind each capture
   acknowledgment to the verified caller, exact claim and receipt, section
   or Skill revision and byte range. Duplicate acknowledgments and mismatches
   leave progress unchanged.
3. Present each required configured or attached Skill through the same cursor,
   one complete body at a time. Report absence explicitly and leave the
   package unloaded. A present broken package, read failure or unverifiable
   freshness cannot count as a skip. Skip already presented content only
   after positively verifying launch, policy and exact content continuity.
   Unknown does not renew freshness. Busy leaves the receipt and cursor intact.
4. Final POP publishes only the prepared path for that exact claim and
   receipt. Persist the publication result before releasing the active hold
   for fresh selection. A late exact retry recovers only its prior path, even
   after a newer reservation. The proposed `pop --claim <id>` selector
   resolves only that exact receipt under the verified caller binding. It
   cannot publish or advance the newer hold. Final POP never selects mail.

Capture acknowledgment advances presentation only. Stdout success and a
visible end token can both survive a client capture that clips the middle.
Missing or incomplete acknowledgment keeps the same byte range pending.
Commit freshness only after all ranges are acknowledged. Every reader still
reads the complete archive through EOF and applies the existing authority
checks before acting, replying or deciding no action is required.

Cursor or command restart creates no generic POP notification. A reminder
for a verified new launch may identify only the exact durable pending claim
and must defer on busy or unverified panes. Empty and duplicate final
operations create no new mail or execution dispatch. Maintain existing
native typed waiter, scoped local external-decision and configured external
routing bindings.

The chosen order is pre-POP, configured H2 pieces, required Skills, then
publish-only POP.
[Shipped dispatch](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/cli/mail_commands.go#L126)
and
[ordered claim test](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/app/workspace_recipient_context_process_test.go#L87)
are historical behavior references for this comparison.

#### 5.2.1. Role-local presentation state

Use one proposed `<workspace-key>/agents/<role>/pre-pop.json` per role.
Derive the workspace key from the canonical workspace root. A tmux session
label can change independently of that root and does not enter the state key.
Record the last complete presentation time and content digest for common
instructions, role instructions and the installed catalog, together with
verified launch identity and policy. Keep one active claim reference, stage,
piece offset and complete-capture confirmation. Update that record under the
existing workspace mutation lock.

For a disposable state root `/tmp/pp209-example/state`, let `fixture-key`
stand for the key derived from the fixture's canonical workspace root. The
paths under `/tmp/pp209-example/state/fixture-key/` have distinct owners.

| Path                                                                  | Responsibility                                         |
| --------------------------------------------------------------------- | ------------------------------------------------------ |
| `agents/builder/pre-pop.json`                                         | Proposed presentation freshness and one active cursor. |
| `skill-loads/builder/recent.json`                                     | Shipped Skill-specific reuse state.                    |
| `skill-loads/builder/<id>.json`                                       | Shipped per-message Skill progress.                    |
| `agents/builder/inbox/<id>.md`                                        | Unclaimed mail.                                        |
| `agents/builder/read/<id>.md` and `agents/builder/read/<id>.pop.json` | Claimed archive and durable POP receipt.               |
| `runtime/binding.json`                                                | Verified runtime binding used for caller admission.    |

The saved identity scopes presentation freshness. Verify admission against
the runtime binding and correlate the hold with the exact POP receipt before
using the cursor. If output was interrupted before the caller retained the
continuation ID, recover it from the verified durable hold even when unread
is zero. A missing or ambiguous receipt for a pending hold blocks selection.
The cursor grants no typed approval authority and does not own archive bytes.

Let in-flight shipped POP and Skill work resume through its original receipt and
per-ID Skill state. A legacy Skill reuse entry cannot prove pre-POP
presentation. Add no per-ID state family for common instructions, role
instructions or catalog output. Existing per-ID Skill records remain subject to
the
[lifecycle tracked in #1245](https://github.com/i9wa4/tmux-panepals/issues/1245).
Preserve records needed by in-flight or recoverable claims and retire each
record only when its lifecycle permits. This proposal authorizes no bulk
deletion or format change to those records.

### 5.3. Presentation and placement

See the
[proposed settings inventory](../../help/panepals-md.md#31-proposed-pre-pop-settings)
for names, order, omission and validation. Keeping selection on one surface
avoids overlapping placement rules. The archive carries mandatory material and
the movable sections not selected for pre-POP. Use the existing stable section
keys for common and role, and a distinct key for the installed catalog so it
does not perturb the required Skill name section. Compare the catalog with
current installed content before reusing an observation. If included in a saved
archive, the catalog reflects availability at assembly time.

The installed catalog displays each resolved canonical name and the
description from its selected SKILL.md. A catalog entry is metadata and does
not establish that the required Skill body was read. Apply normal lookup
precedence before deduplication. A changed description invalidates the
catalog presentation cache independently of required body loading.

At the protected baseline the generated v2 header comment is immediately
followed by the top-level heading. Proposed generated headings have a blank
line before and after each heading except at document boundaries that
already provide separation. This applies only to generated text. Never
normalize sender whitespace. Changing generated padding requires computing
the v2 byte count, insertion offset and digest again.
[Protected renderer](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/cli/recipient_context.go#L205).

Contacts always appears in the archive using the stable `contacts` shuffle
key. Display the verified route and its compact first summary, with a bare
address when no description is available. At the pinned baseline and installed
`1d148945`, the renderer parses either a role or a session-qualified address
and looks up the role in the archive recipient's policy. A remote role with
the same name can therefore display local prose. Explicit directory peers
use caller-side configuration selection, and the routing fingerprint excludes
authored role prose.
[Shipped renderer](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/cli/recipient_context.go#L404-L439)
and
[directory verification](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/verified_directory.go#L153-L217).

A future per-address summary requires the existing verifier to bind the exact
peer address to authenticated remote configuration provenance. Compare local,
parent and child addresses that share one role name but use distinct prose.
Show a bare address when the peer's description is unverified. Every send
still verifies the current native recipient.

The movable
pre-POP kinds are common instructions, role instructions and installed Skill
metadata. Unlisted movable sections enter the archive shuffle. Required Skill
bodies, path handoff and typed correlation are independent of presentation
settings.

Omit generated v4 reply HTML markers in the new archive. Keep the safe exact
reply operation and typed target, preserve sender HTML literally and retain
legacy archive bytes.

### 5.4. Same-pane launch identity

Start from the verified server incarnation, session and pane binding, tty
and pane PID. A shell can keep the same pane PID across agent launches. A
foreground group is a candidate observation. Require the unique actual job
root or independently verified launch identity, matched to the tty and OS
session and correlated to the caller ancestry through helper shells. Verify
stability before and after the observation. A candidate tuple is PID, kernel
start time and process group. Treat reused PID, selection races, conflicting
tty or ancestry, loss of permission, multiple matching jobs, and a wrapper
that can replace a child without changing the observed tuple as Unknown.
An in-place exec or conversation reset can retain the same OS tuple. Use an
application generation only when an existing adapter supplies verifiable
evidence for it. Otherwise return Unknown and reread without claiming a reset.
Avoid fixed provider process-name lists.
[Current tmux binding](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/tmux.go#L363),
[native frame](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/native_frame.go#L74)
and
[status provenance](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/workspace/status_scope.go#L180).

macOS process information and Linux kernel tty, group and start-time fields
describe what a platform could corroborate. The Linux procfs documentation is
a reference for the meaning of those fields. A product dependency on procfs
is outside this design. Existing portable process liveness is independent of
launch ownership and identity. When portable or platform-supported evidence
is insufficient, return Unknown and reread.

A new verified caller can resume the same durable held claim after passing
admission. It starts with its own presentation history and cannot inherit
the previous caller’s freshness or incomplete capture.

On a verified change, invalidate only the presentation history. If an
unprocessed item still needs attention, re-notify the same ID at most once
for the verified new launch. Preserve the existing message, archive bytes,
path, claim and execution decision. Notification requests native terminal
input and must never redispatch execution or create mail. Observe only on a
normal operation. No resident watcher or process control is required.

### 5.5. Claude and Codex inventory

- [POP reader](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/cli/pop_instruction.go#L5).
  `CLAUDECODE=1` selects Read through EOF to avoid shell output truncation.
  Other callers, including Codex, receive direct shell-quoted `cat` guidance. A
  verified file-reader capability could replace the environment hint. The hint
  establishes no identity or authority.
- [Runtime catalog](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/agentruntime/runtime.go#L7),
  [bundled presets](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/config/panepals.md#L1).
  Claude and Codex have separate conventional Skill locations and
  executable/model arguments. Search also includes the common Skill directory.
  Keep launch commands and Skill discovery configurable. Do not infer process
  identity from naming or configured model.
- [Idle compaction detection](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/idle/idle.go#L41).
  Claude accepts normalized conversation-compaction prefixes. Codex matches the
  normalized exact context-compacted line. Other runtimes have no matching rule.
  This is terminal text evidence. Keep runtime-specific marker interpretation
  opt-in and independent of process identity, verified claims and execution
  decisions.
- [Heartbeat configuration](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/config/heartbeat.md#L1),
  [team configuration](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/config/panepals.md#L182).
  Bundled operational routing and guidance are configuration. The archive
  renderer consumes configured context. Retain one configuration source and load
  the role through the verified runtime path.

### 5.6. Proposed tests

Run future isolated no-network fixtures on owned disposable tmux sockets on
macOS and Linux. In one shell and pane, observe a stable job twice, then let
it exit normally and start another job. Bind each observed job to the real
caller path through a helper shell. Exercise a persistent wrapper with a
replaced child, PID reuse with a different injected start time, pipelines,
other panes, permission failure and a race between observations. Require
Unknown and a reread whenever evidence cannot prove continuity. Include
an unchanged OS tuple across in-place exec or conversation reset, both when
an existing adapter verifies a new application generation and when generation
is Unknown. Show a new verified caller resuming the same held claim with
no inherited display freshness. These cases also belong in the proposed
transcript matrix.

Use one unresolved claim, one already answered archive and a completed
execution outcome. Compare IDs, receipt and archive bytes, inbox counts and
dispatch ledger. A reminder must reference the existing unresolved claim.
The answered item stays answered and sends and execution dispatches stay
at zero. For archive coverage include deterministic section order, exact
literal bytes and empty body, malformed YAML, old readers, ordinary
request/reply, typed approval/decline and locally provisioned/configured
external routing. Compare recipient comprehension separately from transport
and byte tests. This is a fixture plan awaiting implementation.

### 5.7. Worked comparison

The protected stock render and the approved private simulation are evidence for
the earlier placement comparison. The final public example pack must show fixed
Contacts in the archive and the claim-first cursor through publish-only POP. It
will include complete selected Skill bodies and the exact generated byte proof.
See the [proposed pre-POP transcripts](recipient-layout-transcripts.md).
