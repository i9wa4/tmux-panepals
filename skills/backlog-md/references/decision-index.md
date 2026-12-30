# Review and use durable knowledge

## 1. Set up one bundle

After the Backlog 2.1.1 cutover, confirm the approved CLI scope and preservation
checks. Verify the immutable upstream pin for the installed official OKF author
and reader Skills and stock validator, and check the declared OKF format. Use
one private `knowledge/` bundle at the verified board Git root, separate from
Backlog's configured state directory. Start with a root index and log and a few
long-lived topics. Keep Backlog tasks, questions, answers and verified standing
records as canonical source records. Existing standing terms and per-invocation
approvals govern actions.

Promote evidence when it supports a reusable decision criterion, project
goal or constraint, or technical procedure. Keep one stable concept per
topic. Include the applicable scope, date, source Task ID and revision, and
relevant exceptions and counterexamples. Keep one-off choices, unresolved
answers and outcomes with their canonical tasks. Mark inferences as advisory.

## 2. Update affected topics

One coordinator writes the bundle. Take changed source revisions from the
existing heartbeat review. Start with its last verified source revision and
leave it unchanged when source coverage has gaps. Include later corrections
to closed tasks. Ignore changes to derived knowledge. Skip a repeated delivery
only when its updates are complete.

Use the pinned official `okf-generate` instructions to update only affected
concepts. Keep a one-off exception within its scope. A verified correction
supersedes the applicable claim and retains its earlier source. A withdrawal
retires the claim and keeps its provenance for audit. Use the last verified
applicable record when a proposed change lacks authority. A withdrawal
prevents fallback to the retired claim.

If an update stops before the checkpoint advances, replay from the verified
source revision. Before generating, reconcile the persisted affected concepts
and root log against the verified source Task IDs, revisions and intended
dispositions. Write only missing or incomplete changes. An unchanged replay
makes zero writes. Rebuild missing derived entries from canonical task history.

Preserve human edits, verification records and valid links. Record generation
accurately. Recheck any verification that predates a change in meaning. Run
the pinned stock validator in strict mode and reread the affected concepts
and root log before advancing the source checkpoint.

## 3. Verify a candidate at its source

Use the pinned official `okf-consume` instructions to find relevant topics
and select a few cases and counterexamples. Read a cited task in the
intended project with authorized `backlog task view <ID> --json`. Require
`schemaVersion: 3`, `kind: task-view`, the canonical Task ID and the cited
revision. Verify that the cited answer or linked standing record supports
the proposed precedent. Leave ambiguous evidence unresolved. If the claim
depends on a cited Git acceptance commit, verify that commit through the
existing submission review. Check current scope, effective date, linked
corrections, expiry, withdrawal and supersession. Exclude a verified
withdrawn precedent even when its historical revision matches. Leave
missing, inaccessible or stale evidence unresolved. A Git snapshot locator
alone cannot confirm the current native task revision.

Record the proposed choice and evidence before observing a new answer.
Distinguish absent evidence, missed retrieval and evidence the reader found
but did not use. Reuse an identical pending question. Apply the existing
approval and delivery rules before acting.
