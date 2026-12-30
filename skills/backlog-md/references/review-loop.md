# Review loop

A parent coordinator sends an assignment to the child session's interface.
The child coordinator matches it to an existing task on the shared board
or records a new assignment if none exists. The child submits the result
with its task ID and evidence. The parent checks the exact submission
before accepting it or returning it for changes.

The reviewer must see the original agreement and one task's changes without
unrelated work on the same board. Local Git history provides the snapshots.
Use the [board check](bootstrap.md) before any Backlog.md command.

Backlog.md commits each create or edit itself, so agents do not commit task
edits. Every step below is one `backlog task edit` call, which makes one commit,
and that commit of the task file is the record. Resolve the task's
project-relative path from the selected project. Verify the task's owning Git
root and express paths relative to it. Use that root throughout review and
acceptance. Find the latest task-file commit with:

```sh
git -C "<task Git root>" log -1 --format=%H -- "<relative current task path>"
```

Use this, not HEAD: with `auto_commit` on, HEAD may be another task's commit.
Give the command the file's current path, taken from the `File:` line of
`backlog task view <id> --plain`, and resolve it again after any title edit. The
names contain spaces: quote every path. Pass the task revision from the same
view to edits that could overwrite newer work, as described in
[safeguards](safeguards.md). Keep the submitted Git commit for review.

- Assign: record request A, constraints, criteria, owner and acceptor in
  one edit of an intake task or create an assigned task with those details.
  For intake, use the first complete assignment commit as the baseline.
  Preserve the original request and intervening corrections.
- Work: edit the task as often as useful. The board is shared, so it also shows
  unrelated tasks.
- Submit: one edit writes the evidence and sets status In Review. That commit is
  the submission. The submitter mails the acceptor the task ID and two hashes:
  the previous
  decision commit (the last Return or Accept of this task, or the first
  assignment commit for a first submission) and the submitted commit. The mail
  is a notice, not the record.
- Return: one edit writes the reason, unmet criteria and next action, and sets
  status In Progress.
- Accept: see Acceptance.

Children use the same loop, with the coordinator as acceptor.

## 1. Review

First check that `<previous>` really is the latest Return or Accept commit of
that file, or its first assignment commit. If unsure, ask the submitter.
For a title-only rename with the same directory and filename prefix, show
the reviewer this task's history using paths relative to its Git root:

```sh
git -C "<task Git root>" log -p -M <previous>..<submitted> -- "<relative task directory>/<task filename prefix> - *"
git -C "<task Git root>" show <previous>:"<relative task path at previous>"
git -C "<task Git root>" log --reverse -p <previous> -- "<relative task directory>/<task filename prefix> - *"
```

The second command shows the baseline file. Check the third command's history
through that commit for the original request, assignment and corrections.
The filename prefix includes the task ID and matches earlier titles in that
directory. If the directory or prefix changed, include every verified
historical path in the range and history queries. Stop and report a gap if the
owning repository or historical paths cannot be verified. Avoid `--follow`
because it can follow copies into another task's history. Read the output
alongside the original criteria, exact artifact revision, reproduction steps
and observed results.

## 2. Acceptance

Accept only when all hold; otherwise do not accept, say which failed and ask for
a new submission:

- The acceptor differs from the assignee and is the one named on the task.
- The task is In Review and the submitted hash equals the task file's latest
  commit (the command at the top). Every Backlog.md edit rewrites the file,
  including its updated time, so any later edit, even one that does not touch
  the criteria, makes them differ. Commits that touch other tasks do not matter.
- The evidence in the final summary was reproduced, not just read.

Read the task revision and confirm the submitted Git hash before writing the
decision. One guarded edit records the decision, final summary and Done:

```sh
backlog task edit <id> -s Done --final-summary "<summary>" \
  --append-notes "Accepted after checking submission <hash>" \
  --revision <revision>
```

After it lands, run:

```sh
git -C "<task Git root>" log -2 --format=%H -- "<relative current task path>"
```

The second line must be the submitted hash; if not, the accept is not valid:
report it and ask for a new submission.

A repeated or delayed decision for a submission after a return, a resubmission
or an accept fails the same check, because the latest commit is no longer that
submission. Keep cancellation distinct from acceptance. Reopening is a new edit
and a new submission; earlier decisions stay readable in the file's history.

Use `backlog task archive <id>` for an explicit archive. Finished records move
to the board's completed directory and unfinished records to its archive tasks
directory, with their IDs preserved. Archiving does not supply acceptance.
Keep source review, isolated CLI evidence and installed rollout evidence
separate when reporting validation.
