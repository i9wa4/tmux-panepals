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
and that commit of the task file is the record. Find the latest one with:

```sh
git -C "$HOME/backlog" log -1 --format=%H -- "<task file>"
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
that file, or its first assignment commit. If unsure, ask the submitter. Show
the reviewer, for this task only:

```sh
git -C "$HOME/backlog" log -p -M <previous>..<submitted> -- "all-projects/tasks/task-<n> - *"
git -C "$HOME/backlog" show <previous>:"<task path at previous>"
git -C "$HOME/backlog" log --reverse -p <previous> -- "all-projects/tasks/task-<n> - *"
```

The second command shows the baseline file. Check the third command's history
through that commit for the original request, assignment and corrections. `<n>`
is the number in the task ID. A title edit renames the task file
(`task-<n> - <title>.md`); the pattern matches the file under every title it
ever had, so the range keeps the commits before the rename. Do not use
`--follow` here: it also follows copies, so a new task can show another task's
history. Read the output with the original criteria beside it, the exact
artifact revision, reproduction steps and observed results. A checked box alone
is insufficient.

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
git -C "$HOME/backlog" log -2 --format=%H -- "<task file>"
```

The second line must be the submitted hash; if not, the accept is not valid:
report it and ask for a new submission.

A repeated or delayed decision for a submission after a return, a resubmission
or an accept fails the same check, because the latest commit is no longer that
submission. Keep cancellation distinct from acceptance. Reopening is a new edit
and a new submission; earlier decisions stay readable in the file's history.
