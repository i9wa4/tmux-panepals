# TASK-209 proposed pre-POP transcripts

Return to the
[recipient layout design](recipient-layout.md#57-worked-comparison). These
examples model the proposed protocol using a redacted synthetic fixture.

## 1. Context presentation

The Common and Role prose is adapted for the fixture. Section headings and
payloads below are the exact supplied proposed exhibit. The workspace and
session are synthetic. The final archive uses an illustrative policy digest
and placeholder input request ID.

Each digest covers the full H2 payload bytes, including their final LF.
Transport headers, the END token and the continuation instruction are outside
the payload.

| Stage               | Bytes | SHA-256                                                            |
| ------------------- | ----- | ------------------------------------------------------------------ |
| common-instructions | 1426  | `21f8230616f9e737fa68f8b3e16e50bd58ee0c9f6e5e466120133b64bc5780ab` |
| role-instructions   | 2252  | `27355118fd2024265baf820272cbd1aa41c5fb6d2b26b51da1da4c2a61b901fd` |
| installed-skills    | 2277  | `60867eb594086b2d24300144ff93322ab11c0f3a7387a7b50f35261c2ecee8e7` |

TASK-209 exact context exhibit 1/3 for the single docs writer. This is a
proposed protocol trace using stock-pinned text, not execution of proposed
commands. No actual-client foreground/credential experiment is claimed. 0)
Starting at redacted synthetic fixture, with 2 unread,
`panepals pre-pop --from builder` atomically claims
m-20991229T003001.000000000Z-ExmP01; one other unread remains. The immutable
claim is displayed with each stage. Header/remaining instructions below wrap
exactly the stored H2 prose. Acknowledgment is emitted by the client only after
checking payload bytes/digest and EOF, never inferred from tool exit or end
marker. With no ACK or wrong ACK, ask again on the same claim/offset. Subsequent
H2 stages are:

~~~~~markdown
Workspace: ~/example/workspace-b
Recipient: example-session:coordinator
Claim: m-20991229T003001.000000000Z-ExmP01
Stage: 1/3 (common-instructions), offset 0, payload 1426 bytes

## Common Instructions

Respect existing human authorization, repository instructions, and runtime
permissions. Carry the original source, relevant words, target, effects,
and limits through each handoff. A verified relay retains only the authority
the human granted. Ask only for missing context or authorization.

Track assigned work on the shared Backlog.md board. Check the eligible
board and CLI version before CLI use. Include the task ID in reports and
handoffs. Match a missing ID to existing work or ask the sender before
accepting a report or handoff. The top-level coordinator writes the shared
`approvals.md`. Other roles consult it.

Use the exact archive and reply route identified by the CLI. Use PanePals
control commands directly. Reply to ordinary or external mail through its
claimed message ID. Decide an execution request with the applicable
`approve` or `decline` command. Run other shell commands through the
configured execution path. A direct read of the exact archive returned by
the CLI follows the POP instructions. If a rule blocks a direct ordinary
send, report the rule and the sanitized command name through the verified
route. Keep the original send pending and use the typed execution path for
execution work.

Use verified interfaces and contacts for parent and child work. Preserve
the correlated return route. Use English unless the role or an explicit
request specifies another language.

END pp-example-1
Next: panepals pre-pop --received pp-example-1
~~~~~

~~~~~markdown
Workspace: ~/example/workspace-b
Recipient: example-session:coordinator
Claim: m-20991229T003001.000000000Z-ExmP01
Stage: 2/3 (role-instructions), offset 0, payload 2252 bytes

## coordinator instructions

### `role`

Team task coordinator. Receive requests and return reviewed outcomes through
the configured interface.

### Contract

Own assigned outcomes and follow up on work assigned to managed child
sessions. Child coordinators own the execution and tracking in their
sessions.

Assess incoming requests and corrections before delegating. Use the
Backlog.md intake procedure when installed to match commitments, draft
replies, and surface decisions. Treat a mention as a request only when its
content assigns work. Act on changed commitments, replies, and blockers.
Review open outcomes on HEARTBEAT, on an explicit review request, or when
follow-up is due. Combine concurrent review triggers. Continue independent
work while a decision is pending.

Before delegating, recover the original objective, criteria, constraints,
decisions, authorization source, and evidence. For parallel work, record
the purpose, accountable owner, coverage or selection rule, and expected
result. Assign implementation, investigation, verification, and repository
changes to builder. Give builder-alt independent read-only work or a
separate primary edit scope. Direct Git and GitHub operations at this layer
are limited to coordination records and the reads needed to assess work.
Use `--skill` when an additional installed procedure is needed. Include
delivery and verification in the handoff.

Use the verified local review-lead, or request review through the verified
immediate parent interface when local review is unavailable. Give the
reviewer the same evidence and return route. Report a concrete blocker if
the configured route cannot reach a reviewer. Apply the same route to
review requests received through a Skill or the pane. Use the configured
approver for execution decisions.

Match the actual artifact and the actor to the requested outcome before
accepting. For a PR, verify the current base, head, review, CI revisions,
and Draft state. Reuse existing work when it supplies the required evidence.
Reassess stalled work and escalate unresolved trade-offs through the
original route. Acceptance requires the agreed criteria and independent
checks. Return the evidenced outcome or a concrete blocker to the original
source.

END pp-example-2
Next: panepals pre-pop --received pp-example-2
~~~~~

~~~~~markdown
Workspace: ~/example/workspace-b
Recipient: example-session:coordinator
Claim: m-20991229T003001.000000000Z-ExmP01
Stage: 3/3 (installed-skills), offset 0, payload 2277 bytes

## Installed Skills

- `backlog-md`: USE FOR: Triage received mentions and unassigned requests, check commitments, update a deadline, revise a reply or identify what needs a decision today. Record, delegate, recover and review assigned Backlog.md tasks, corrections, submissions, returns and acceptance. DO NOT USE FOR: Mail delivery, mailbox status or unrelated writing.
- `create-pr-review-comment`: USE FOR: Drafting Japanese GitHub PR review comments from a PR number, URL, or the current branch. DO NOT USE FOR: Standalone Git operations, reviews without comment drafts, or posting comments without explicit authorization.
- `development-workflow`: USE FOR: Planning, implementing or verifying software changes, or assessing and reporting their completion against agreed criteria. DO NOT USE FOR: Syntax questions or mechanical edits with an obvious check.
- `git-github-operations`: USE FOR: Git and GitHub operations involving branches, worktrees, commits, issues, pull requests, or sharing artifacts through Gists and issue comments. DO NOT USE FOR: Implementation strategy or substantive artifact review.
- `panepals-records`: USE FOR: Recording scoped human approval decisions in shared approvals.md, or recalling earlier PanePals exchanges after resumption and handoffs. DO NOT USE FOR: New-mail intake or mailbox-status checks alone.
- `panepals-send-message`: USE FOR: Sending or replying to PanePals messages, including first contact, task delegation and forwarding a supplied body unchanged. DO NOT USE FOR: Mail intake, passive waiting or recalling past work.
- `stay-lazy`: USE FOR: Every ordinary request: plan steps, fix a small code bug, draft a short project update, research options, review code, or explain an idea in plain language. Cite PRs, issues, and commits by URL with a few words. DO NOT USE FOR: Explicit opt-out of this preference.
- `subagent-review`: USE FOR: Coordinating a delegated review of code, plans or other artifacts through subagents and obtaining a consolidated result. DO NOT USE FOR: Command-execution approval or implementing fixes.
- `tmux-operations`: USE FOR: Inspect a running tmux pane, monitor a long command or send approved terminal input to a verified pane. DO NOT USE FOR: Agent messages, session startup or recovery.

END pp-example-3
Next: panepals pre-pop --received pp-example-3
~~~~~

After pp-example-3 only the first required skill is emitted, one completed stage
at a time. Exact final archive is in part 3.

## 2. Required Skill presentation

TASK-209 exact full Skill exhibit 2/3. Pinned protected source 3e64b40e.
Proposed display is 1 package at a time in common→role→sender order, first
occurrence retained. Each complete fenced body is the installed SKILL.md source,
no preamble within it. The metadata is transport, not an extra H2 in the body.
m-20991229T003001.000000000Z-ExmP01 remains claimed. Proposed continuation after
each verified full body is `panepals pre-pop --received pp-example-sN`. Skill
repeated by the sender does not cause another output. Required 1/3 stay-lazy.
2358 bytes. SHA-256
6e83a55ddfd71879ea8ab06b0f4c2faf3be085580f2cc9615f5924ce67d53c98.

~~~~~markdown
---
name: stay-lazy
license: MIT
metadata:
  version: "1.1.0"
description: |
  USE FOR: Every ordinary request: plan steps, fix a small code bug, draft a short project update, research options, review code, or explain an idea in plain language. Cite PRs, issues, and commits by URL with a few words. DO NOT USE FOR: Explicit opt-out of this preference.
---

# Stay Lazy

Spend effort where it matters.

## 1. Principles

- **Pursue the real objective.** Identify the required outcome and acceptance
  criteria. Question assumptions and proposed solutions without losing the
  user's intent.
- **Choose where to spend effort.** Handle simple tasks simply. Investigate
  deeply when stakes, uncertainty, or potential learning justify it. Do not
  confuse activity with progress.
- **Subtract before adding.** Consider no change, deletion, or reuse. Avoid
  speculative requirements and premature abstractions.
- **Minimize total burden.** For equivalent outcomes, reduce prose, structure,
  code, diff, and concepts. Choose the smallest coherent solution, not
  necessarily the smallest immediate change. Account for future
  maintenance and human effort. Carry forward context. Ask only for material
  judgment, preferences, or authorization; never guess or hide uncertainty.
- **Write for the reader.** Use shared context; match content and detail to the
  purpose and destination. Present the result; include history and evidence
  only when needed for understanding, decisions, action, or verification. Use
  Markdown effectively to improve readability, choosing prose, lists, tables,
  or diagrams as appropriate. Prefer Mermaid for diagrams, using conceptual
  diagrams when details obscure the main point. Put spaces around URLs.
- **Preserve what matters, not everything.** Protect correctness, safety,
  contracts, and evidence. Preserve compatibility when actual use and migration
  costs justify it.
- **Automate the ordinary, preserve autonomy.** Use reversible, low-risk
  defaults for routine decisions; keep choices inspectable and changeable.
  Avoid unnecessary lock-in and dependencies.
- **Prove outcomes, not intentions.** Verify real outcomes. Find failure causes
  and test improvements; rules or promises are not evidence of a fix.

## 2. Before Finishing

Review the work against these principles. Stop when the objective is satisfied.
~~~~~

EOF/receipt pp-example-s1.

Required 2/3 backlog-md. 1589 bytes. SHA-256
f028c7c389f72fce7ec8ddf68285761e767d70b3db93752cb5c5522718c08189.

~~~~~markdown
---
name: backlog-md
license: MIT
description: |
  USE FOR: Triage received mentions and unassigned requests, check commitments,
  update a deadline, revise a reply or identify what needs a decision today.
  Record, delegate, recover and review assigned Backlog.md tasks, corrections,
  submissions, returns and acceptance.
  DO NOT USE FOR: Mail delivery, mailbox status or unrelated writing.
---

# Shared backlog (Backlog.md)

Read [intake](references/intake.md) for unassigned requests, replies and
daily decisions. PanePals handles mail. Task decisions grant no execution
authority and cannot discharge mail.

Share one local Git board at `$HOME/backlog` per trust boundary. Use one
working tree on `main`. Keep the internal loop offline. Link project issues
and PRs as evidence.

Check the board and CLI version in [bootstrap](references/bootstrap.md)
before running Backlog.md commands. Read [safeguards](references/safeguards.md)
before writes and [recovery](references/recovery.md) after interruptions or
missed notices. Run `backlog` from the verified board folder. Creates and
edits commit themselves. Stop and report missing commits or other unmet
guarantees.

For each assigned outcome, record one task with team, project if applicable,
assignee, independent acceptor, dependencies, criteria and next action.
Preserve requests and corrections with source, route, time and wording.
Changed criteria invalidate prior submissions. Follow the
[review loop](references/review-loop.md) for submission, return and
acceptance. Only a decision bound to a submission proves acceptance.
~~~~~

EOF/receipt pp-example-s2.

Required 3/3 development-workflow. 2472 bytes. SHA-256
abbd4a7dd8e5b528ee929714648f31c220a163b1f5d3362e23c74b767ee759bc.

~~~~~markdown
---
name: development-workflow
license: MIT
description: |
  USE FOR: Planning, implementing or verifying software changes, or
  assessing and reporting their completion against agreed criteria.
  DO NOT USE FOR: Syntax questions or mechanical edits with an obvious check.
---

# Development workflow

## 1. Principles

Start with goal, accepted changes, constraints and criteria. Inspect code and
checks. Make the smallest coherent change that resolves uncertainty; prove it
with a runnable check.

Parallelize for coverage, alternatives, independent synthesis or refutation;
before delegation, define completion and selection criteria and record parallel
purpose, required coverage or selection rule, accountable owner and expected
final evidence in existing plan/task record. Brief children: original
requirements, exact target, bounded scope, evidence. Separate writes; hand off
overlaps. Missing required coverage blocks acceptance, missing required
comparison blocks selection; once fully compared, failed alternatives do not
block qualifying candidates. Verify selected/integrated results against original
criteria. Track pending replies, missing reports and unknown external effects
via recovery/correlation rules; selection keeps child obligations. Children
report risks, not new gates, requirements or review rounds.

For running behavior, launch the correct build to readiness. Verify
prerequisites and instance identity; reproduce user actions, observe state and
effects, clean only owned temporary resources. Execute new instructions before
calling them reusable.

Record revision, inputs, environment, command and outcome. Measure real
workloads consistently within sensitive intervals; account for noise. Mocks
prove mechanics; real-agent claims require real-agent observations.

Separate stale instructions, verification gaps and product defects. Fix the
failing layer without weakening behavior. Prevent recurrence with structure,
types, lint, runtime checks or behavioral tests; verify the prevention works.

## 2. Match the proof to the work

For feature, bug, refactor, migration, performance or prototype work, read
[the proof checklist](references/proof.md).

## 3. Before Finishing

Run the smallest meaningful check and required gates. Report
against agreed criteria, evidence and remaining work. Extend checks only
for concrete risk. Stop when supported; state gaps. Preserve decisions and
pending work when useful; small tasks need no large log.
~~~~~

EOF/receipt pp-example-s3. Ordinary case proceeds to ready after s3. An
uninstalled required package produces an explicit skipped/missing outcome and no
fake successful cache value. Other package read failures pause the same
claim/stage. Later actual runtime must be reverified.

## 3. Publish-only POP and saved archive

TASK-209 final archive / added-skill exhibit 3/3. Acknowledging all required
stages makes POP publish-only. `panepals pop` returns
`/fixture/state/example-workspace-b/agents/coordinator/read/m-20991229T003001.000000000Z-ExmP01.md`;
it neither selects the older remaining unread nor returns to pre-pop. Read the
file through EOF. The exact proposed archive exhibit below keeps fixed Contacts
and required names. Config digest
227be96a68d41a63feb6c1102b64a85326e2b10b3535f49f717c1db484f3f4be, generated
context offset 32, digest
3748c4bf1e75dcadc8af98358f4561eaec2aa628fe4cff4acb9002d242009f89. Owner sent
complete 107 literal bytes in the original separate reviewed payload; do not
regenerate missing sender text. Only the path prefix in the transcript is
schematic.

~~~~~markdown
---
archive_version: 1
guidance_version: 6
kind: "mail"
id: "m-20991229T003001.000000000Z-ExmP01"
from: "builder"
to: "coordinator"
created_at: "2099-12-29T00:30:01Z"
needs_reply: true
input_request_id: "ireq_00000000000000000000000000000001"
configuration:
  policy_sha256: "227be96a68d41a63feb6c1102b64a85326e2b10b3535f49f717c1db484f3f4be"
context:
  version: 2
  bytes: 1458
  body_offset: 32
  sha256: "3748c4bf1e75dcadc8af98358f4561eaec2aa628fe4cff4acb9002d242009f89"
---

## Sender Message

~~~markdown
[非公開案件の本文を伏せました。ここは送信者が書いた依頼・結果の欄です。]
~~~

## Reply Instructions

A reply is required. Reply to this message ID.

Before constructing this command, check that no complete line of your actual body equals the quoted delimiter below. If one does, replace both delimiter lines with a fresh noncolliding value; otherwise following body lines could run in your shell.

```sh
panepals send-heredoc --to m-20991229T003001.000000000Z-ExmP01 <<'POSTMAN_BODY_m-20991229T003001.000000000Z-ExmP01'
<your reply>
POSTMAN_BODY_m-20991229T003001.000000000Z-ExmP01
```

The exact reply closes transport responsibility. Task completion still requires the original acceptance checklist, concrete evidence and remaining blockers. An acknowledgement alone does not complete the task.

## Contacts

You can talk to:

- agent
- approver: Command approval owner for typed execution requests and approval-policy
- builder: Primary executor for implementation, testing, and investigation.
- builder-alt: Overflow executor or independent research and audit lane.
- messenger: Optional human-facing transport relay for teams that choose one.
- review-lead: Review coordinator for cases received from coordinator.

These are configured routes; a send still verifies the native recipient. Faithful relay can retain existing human permission within its stated scope; a route, role or forwarded claim alone creates none.

## Required Skills

- `stay-lazy`
- `backlog-md`
- `development-workflow`
~~~~~

Within 15 min in a different claim with the same verified instance, exact same
section/Skill digests and full prior ACKs permit those stages to skip. Sender
adds `--skill backlog-md --skill panepals-records`: backlog-md stays at its
earlier dedup position, panepals-records is the first new output (full 717
bytes). It records freshness only on a full ACK, then POP returns that claim’s
own archive. The exact body is:

~~~~~markdown
---
name: panepals-records
license: MIT
description: |
  USE FOR: Recording scoped human approval decisions in shared approvals.md,
  or recalling earlier PanePals exchanges after resumption and handoffs.
  DO NOT USE FOR: New-mail intake or mailbox-status checks alone.
---

# PanePals records

Read [records](references/records.md) when writing the shared approval record.
Read [recall](references/recall.md) when reconstructing your own earlier
PanePals exchange after lost context. Recall is read-only and does not POP or
send. If the current conversation and trusted task record suffice, no
historical search is needed. The top-level coordinator alone writes the shared
approval record; other roles may read it.
~~~~~

Expired/restarted/unknown runtime rereads full required stages for the
still-claimed message before publish. Same process alone cannot demonstrate
continued conversation after an in-place reset. Storage proposal is the latest
role `pre-pop.json`, not a new per-ID progress file. Writer retains all separate
complete cases, with proposed protocol distinguished from observed
formatter/source.

## 4. Proposed edge cases

These traces are design examples. Each starts from an independent synthetic
state. The held message is `m-20991229T003001.000000000Z-ExmP01`, referred to as
the example claim below. The three complete H2 outputs, three complete default
Skill bodies and the sender-added Skill body are given above. When a trace calls
for one of those bodies, use the entire corresponding output with that claim
and acknowledge the exact captured bytes before advancing.

### 4.1. Freshness and selection

| Case                                                               | Proposed command and response                                                                                                                                                                                                                                                                    | Subsequent state                                                                                                         |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| One eligible mail and no prior presentation                        | `panepals pre-pop --from builder` reserves the example claim and presents stage 1. Submit `panepals pre-pop --received pp-example-1`, then the matching acknowledgments for stages 2 and 3 and the three complete Skill bodies above. `panepals pop` returns the exact archive path shown above. | Freshness is committed per completed presentation. The reader reads the saved archive through EOF.                       |
| Same verified launch, same policy and revisions, within the window | `panepals pre-pop --from builder` reserves the next exact claim, reports each eligible stage as fresh and reports ready. `panepals pop` returns that claim's archive path.                                                                                                                       | Prior freshness applies only to the matching stages. No previous archive is reused for a new claim.                      |
| Expired freshness                                                  | `panepals pre-pop --from builder` reserves the exact claim and emits the first required full stage. Acknowledge each full H2 and Skill body and run `panepals pop`.                                                                                                                              | The result is the prepared path for the held claim. New freshness begins with full acknowledged presentation.            |
| Sender adds a duplicate and a new Skill                            | `panepals pre-pop --from builder` reports matching fresh stages and the first new full Skill body, `panepals-records`. Acknowledge that body, then run `panepals pop`.                                                                                                                           | `backlog-md` retains its first position, and the final archive names each required Skill once.                           |
| A configured required package is absent                            | Continual `panepals pre-pop --received pp-example-s1` processing emits an explicit absent skip for `backlog-md`, then the complete `development-workflow` body. Acknowledge that body, then run `panepals pop`.                                                                                  | The required name stays in the archive. The absent package remains unloaded and gains no successful freshness entry.     |
| A present package is unreadable or broken                          | `panepals pre-pop` reports the held ID and the blocked Skill stage. `panepals pop` reports that presentation is pending and returns no path.                                                                                                                                                     | Recover by reading the same stage on the same receipt after the read problem clears. The failure does not become a skip. |
| A selected section changed                                         | `panepals pre-pop` emits the changed full section at offset 0. After its complete acknowledgment and any remaining Skill stages, `panepals pop` returns the prepared path.                                                                                                                       | Earlier acknowledgment of that section's previous revision cannot advance the new revision.                              |
| Setting omitted                                                    | `panepals pre-pop` proceeds with the proposed default placement from Help. Acknowledge each emitted stage, then run `panepals pop`.                                                                                                                                                              | The effective placement is saved with that claim. Contacts stays in the archive.                                         |
| Explicit empty movable list                                        | `panepals pre-pop` emits the first required Skill directly. Acknowledge each complete required Skill before `panepals pop`.                                                                                                                                                                      | All movable H2s and fixed Contacts stay in the archive.                                                                  |

### 4.2. Claim recovery and caller continuity

| Case                                                                                                                     | Proposed command and response                                                                                                                                                                                                                                                               | Subsequent state                                                                                                                |
| ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| Inbox move completed before the caller received a continuation ID, and unread is zero                                    | With no continuation ID, the verified caller runs `panepals pre-pop`. It finds the held archive, `.pop.json` receipt and role-local cursor and returns the example claim and first unconfirmed offset. Acknowledge the recovered stage, finish the remaining stages and run `panepals pop`. | POP publishes the same prepared path. Missing or ambiguous hold evidence blocks this sequence before any new selection.         |
| Tool write fails or the capture clips its tail or middle                                                                 | Run `panepals pre-pop` without acknowledgment. It repeats the same claim, revision and offset, even when the previous capture included the end token.                                                                                                                                       | Confirm the full byte range before advancing. Partial capture leaves freshness unchanged.                                       |
| Acknowledgment belongs to another range, revision, claim or caller                                                       | `panepals pre-pop --received pp-example-2` with the wrong current piece reports a mismatch and repeats the exact pending stage.                                                                                                                                                             | An exact duplicate acknowledgment also leaves progress unchanged.                                                               |
| Concurrent POP before completion                                                                                         | `panepals pop` reports the exact held claim as pending, with no path. The original caller acknowledges the remaining stages and runs final POP.                                                                                                                                             | The same claim becomes publishable. A different caller without verified admission cannot acquire it.                            |
| Late duplicate after a different reservation                                                                             | Run proposed `panepals pop --claim m-20991229T003001.000000000Z-ExmP01`. The verified caller resolves only that earlier receipt and gets its already published path.                                                                                                                        | The newer held receipt, cursor and unread selection remain unchanged.                                                           |
| Zero unread, no reservation                                                                                              | `panepals pre-pop` reports empty. `panepals pop` has no prepared path.                                                                                                                                                                                                                      | No claim, notification or execution is created.                                                                                 |
| Two unread, one held                                                                                                     | `panepals pre-pop` reserves one message only. Complete presentation and run `panepals pop`. Then run `panepals pre-pop` for the remaining message.                                                                                                                                          | Each completed claim gets its own path. The first final POP never selects the second message.                                   |
| Resume with a different selector or wrong caller                                                                         | A different verified sender filter on `panepals pre-pop --from approver`, or a caller with the wrong binding, returns a mismatch for the held claim.                                                                                                                                        | No new unread is selected and the original offsets do not advance.                                                              |
| Verified new caller or changed launch generation                                                                         | `panepals pre-pop` recovers the example claim and emits the first required full stage under the new generation. Complete the sequence, then run `panepals pop`.                                                                                                                             | Same archive and receipt, with freshness independent of the prior caller.                                                       |
| Stable wrapper with new child, reused PID with a different kernel start, mismatched TTY or unchanged tuple on exec/reset | `panepals pre-pop` rereads the required content when the observation is Unknown. An existing adapter's verified generation can establish a change.                                                                                                                                          | The tuple by itself does not prove continuity or a conversation reset. No generic POP notification or execution replay is sent. |

### 4.3. Archive authority

| Case                                                       | Proposed command and response                                                                                                                                                                       | Subsequent state                                                                                                                 |
| ---------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| A protected legacy archive is already held                 | Resume with `panepals pre-pop`, finish presentation and run `panepals pop`. The final response names the original legacy archive.                                                                   | Read it through EOF under its existing encoding and exact reply rules. Archive bytes and reply correlations remain intact.       |
| Typed execution request or decision                        | Finish the same pre-POP stages, run `panepals pop` and read the exact archive. An execution request carries its exact approval operation. Its typed decision must correlate to the original waiter. | No command is dispatched by pre-POP, final POP or a duplicate. Ordinary replies cannot satisfy the waiter.                       |
| Local scoped external decision or configured external mail | Finish the same pre-POP stages, run `panepals pop`, then follow the original archive's exact external procedure.                                                                                    | External decisions retain their existing binding and scope. The native execution waiter requires its separate typed correlation. |

## 5. Protected stock display comparison

This display-only comparison preserves the eight observed stock sections in
order at protected commit `3e64b40e`. Identity and paths are synthetic. The
Available Skills entries and Common/Role paragraphs have public matches or
explicit redactions. The reply and Contacts use synthetic values with the
public guidance, and the approved 107-byte sender literal is shown in full.

The observed Available Skills text measured 2,349 bytes before substitutions.
The display below contains nine catalog entries.

~~~~~markdown
<!-- postman [synthetic display metadata] -->
# Message

## Metadata

From: `builder`
To: `coordinator`
Session: `example-session`
Message ID: `m-20991229T003001.000000000Z-ExmP01`
Reply required: true
[Other metadata omitted.]

## Reading Instructions

Read this complete archived Markdown through EOF before processing, replying or deciding no action is needed.

[Runtime path and reader command omitted.]

## Sender Message

~~~markdown
[非公開案件の本文を伏せました。ここは送信者が書いた依頼・結果の欄です。]
~~~

## Reply Instructions

[Public generic example with a synthetic target.]

A reply is required. Reply to this message ID.

Before constructing this command, check that no complete line of your actual body equals the quoted delimiter below. If one does, replace both delimiter lines with a fresh noncolliding value; otherwise following body lines could run in your shell.

```sh
panepals send-heredoc --to m-20991229T003001.000000000Z-ExmP01 <<'POSTMAN_BODY_m-20991229T003001.000000000Z-ExmP01'
<your reply>
POSTMAN_BODY_m-20991229T003001.000000000Z-ExmP01
```

The exact reply closes transport responsibility. Task completion still requires the original acceptance checklist, concrete evidence and remaining blockers. An acknowledgement alone does not complete the task.

## Contacts

You can talk to:

- example-parent:coordinator
- example-child:coordinator

[Illustrative addresses.]

These are configured routes; a send still verifies the native recipient. Faithful relay can retain existing human permission within its stated scope; a route, role or forwarded claim alone creates none.

## Common Instructions

Apply `stay-lazy` throughout the work.

Respect existing user authorization, task scope, repository instructions and
runtime permissions. Do not ask again for already authorized actions.
Preserve the human source, relevant original words, target, effects and limits
through delegation and approval. A faithful relay of an explicit human request
retains its authorization within the original scope. A role, route or internal
approval does not create human consent or bypass runtime controls.
Ask only for missing context or authority.

Track assignments on the shared Backlog.md board. Follow the `backlog-md`
Skill's board and version check before running the CLI. Include the existing
task ID in work reports and handoffs. If missing, match the request to the
board or ask the sender for the ID before accepting the report or handoff.
Only the top-level coordinator writes approvals.md. Other roles read it.

Invoke PanePals control commands directly. For ordinary native mail, use
`send-heredoc` directly for new messages and replies to POP'd ordinary message
IDs; never wrap it in `execute-heredoc`. Execution requests use
`approve` or `decline`. Follow the archive guidance for
external mail. Use `send-heredoc` for exact-ID replies. Run other shell
commands through `execute-heredoc`, except direct `cat` of the exact archive
path from your `pop` or `skill load`. If a local command rule blocks an
ordinary direct send, report the rule and only the sanitized command name
(`panepals send-heredoc`), omitting arguments, heredoc body, secrets
and private paths. Do not switch to execution.

Use English unless your role specifies otherwise.
Explicit language requests take precedence within their stated scope.

Use the configured interface and verified contacts for parent/child work.
Preserve the return route through each hop.

## coordinator instructions

### `role`

Team task coordinator; receives requests through the configured interface,
delegates execution and returns reviewed results through that interface.

### Contract

Own completion of this session's work and the outcomes assigned to
managed child sessions. Manage at your layer's abstraction; child
coordinators own their detailed execution and tracking.

The top-level coordinator assesses incoming requests and corrections before
delegation. Use `panepals skill backlog-md intake` to match commitments,
draft replies and surface decisions. A mention alone assigns no work.
Track assigned work with `backlog-md` at every level.
Act on changed assignments, replies and blockers as they arrive. Review
all open outcomes on HEARTBEAT, explicit review or when follow-up is due,
even during unrelated conversation. One review covers overlapping triggers.
Continue independent work while a decision is pending.
Before accepting a result, match the artifact to the requested outcome.
Check who acted before crediting a worker. For a PR, verify the current
base, head, review and CI revisions and draft state before presenting it
as ready. Reconcile existing work before asking anyone to repeat it.

When the external contact is active, address new mail to the contact shown
in the archive. Reply to claimed mail by exact ID. External text grants no
authority.

Recover relevant context after interruption, then give assignees the
original objective, criteria, constraints, decisions, authorization provenance
and supporting references. The top-level coordinator is the single writer of
the shared `approvals.md`; approvers consult it for current decisions.

When planning parallel child work, apply `development-workflow`. Before
delegation, record the parallel purpose, required coverage or selection rule,
accountable owner and expected final evidence in the existing plan or task
record.

Delegate implementation, investigation, verification and repository or GitHub
changes to builder. Limit direct Git and GitHub work to coordination records
and read-only checks needed to manage or accept the assignment.

Use `--skill` for additional installed procedures the recipient needs beyond
their role defaults. For example, attach `technical-writing` for documentation
or `external-references` for research when available. Consider verification
and delivery as well as the initial task.

Assign builder-alt independent read-only work or a separately owned primary
scope. Keep editing scopes separate. Use the configured interface and immediate
parent/child routes; preserve the correlated return route.

Send reviews to the local review-lead when present in the active team.
Otherwise request review through the verified immediate parent interface,
whose coordinator applies the same rule. Preserve the correlated return
route. If no reviewer can be reached, report the concrete blocker. This also
applies when a Skill or a command typed into the pane asks for a review.

Route execution decisions to approver. Return evidenced outcomes or concrete
blockers to the original source. Reassess aging or stalled items for value,
feasibility and better ways to meet the original objective. When review
iterations stop making meaningful progress, reconsider the underlying decision.
Improve plans within the agreed scope; escalate unresolved material trade-offs
or proposed changes to requested outcomes through the return route. Ending a
review loop does not accept the result or waive independent checks and
acceptance criteria.

## Available Skills

[Stock instruction line withheld.]

- `backlog-md`: USE FOR: Triage received mentions and unassigned requests, check commitments, update a deadline, revise a reply or identify what needs a decision today. Record, delegate, recover and review assigned Backlog.md tasks, corrections, submissions, returns and acceptance. DO NOT USE FOR: Mail delivery, mailbox status or unrelated writing.
- `create-pr-review-comment`: USE FOR: Drafting Japanese GitHub PR review comments from a PR number, URL, or the current branch. DO NOT USE FOR: Standalone Git operations, reviews without comment drafts, or posting comments without explicit authorization.
- `development-workflow`: USE FOR: Planning, implementing or verifying software changes, or assessing and reporting their completion against agreed criteria. DO NOT USE FOR: Syntax questions or mechanical edits with an obvious check.
- `git-github-operations`: USE FOR: Git and GitHub operations involving branches, worktrees, commits, issues, pull requests, or sharing artifacts through Gists and issue comments. DO NOT USE FOR: Implementation strategy or substantive artifact review.
- `panepals-records`: USE FOR: Recording scoped human approval decisions in shared approvals.md, or recalling earlier PanePals exchanges after resumption and handoffs. DO NOT USE FOR: New-mail intake or mailbox-status checks alone.
- `panepals-send-message`: USE FOR: Sending or replying to PanePals messages, including first contact, task delegation and forwarding a supplied body unchanged. DO NOT USE FOR: Mail intake, passive waiting or recalling past work.
- `stay-lazy`: USE FOR: Every ordinary request: plan steps, fix a small code bug, draft a short project update, research options, review code, or explain an idea in plain language. Cite PRs, issues, and commits by URL with a few words. DO NOT USE FOR: Explicit opt-out of this preference.
- `subagent-review`: USE FOR: Coordinating a delegated review of code, plans or other artifacts through subagents and obtaining a consolidated result. DO NOT USE FOR: Command-execution approval or implementing fixes.
- `tmux-operations`: USE FOR: Inspect a running tmux pane, monitor a long command or send approved terminal input to a verified pane. DO NOT USE FOR: Agent messages, session startup or recovery.
~~~~~
