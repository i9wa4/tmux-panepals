---
name: backlog-md
license: MIT
description: |
  USE FOR: Recording, delegating, recovering and reviewing assigned work on
  the shared local Backlog.md backlog, including human corrections,
  submissions, returns and acceptance.
  DO NOT USE FOR: Mail intake, mailbox status, or work that keeps its record
  in `tasks.md`.
---

# Shared backlog (Backlog.md)

One local Git repository at `${PANEPALS_BACKLOG_ROOT:-$HOME/backlog}` holds the
shared backlog for all projects: one `main` branch, one working tree, one board
of Backlog.md task files. No per-task clones, branches or worktrees, and no
network, credentials, GitHub Issues, PRs or daemon on the internal loop. Link
project Issues and PRs from tasks.

Read [bootstrap](references/bootstrap.md) before the first use or when the
backlog is missing. Read [review](references/review-loop.md) to submit, return
or accept. Read [safeguards](references/safeguards.md) before any mutation, and
[recovery](references/recovery.md) after a restart or a missed notification.

Rules:

- Keep one task per independently assigned outcome, with `--project <repo>` and
  `-l team:<team>`. Use stable scope/role assignees, parent and dependency IDs,
  criteria, decisions and next action. The acceptor is named on the task and
  differs from the assignee.
- Record each human request and correction in the task, with its source and
  route, time and words, instead of rewriting the original agreement. A
  changed criterion invalidates an earlier submission.
- Call `backlog` plainly: change into the board folder, then read. Write only
  through `scripts/backlog-lock`, with explicit paths, and never commit
  unrelated edits. Use `git -C "$BACKLOG_ROOT"`.
- Board status is a view, not proof. A checked box, a status edit or a
  notification cannot accept work; only a recorded decision bound to a
  submission can.
- A task decision does not authorize execution or discharge unrelated mail.
  Notify through PanePals; the backlog is not a mailbox.
- Report any guarantee this Skill cannot enforce instead of relaxing it.

Get the helper path from `panepals resources` when needed.
