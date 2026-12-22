---
name: backlog-md
license: MIT
description: |
  USE FOR: Triage requests, mentions and corrections already received,
  identify commitments, draft replies about them, or answer what needs
  attention today. Track, delegate, recover and review assigned work in
  Backlog.md, including submissions, returns and acceptance.
  DO NOT USE FOR: Fetching or sending mail, checking mailbox status, or
  drafting unrelated text.
---

# Shared backlog (Backlog.md)

Read [intake](references/intake.md) to assess a request before assignment,
draft a reply or review what needs attention. PanePals handles mail delivery.

Within one trust boundary, `$HOME/backlog` holds the local Git board for all
projects: one `main` branch, one working tree, one board of Backlog.md task
files. No per-task clones, branches or worktrees, and no network, credentials,
GitHub Issues, PRs or daemon on the internal loop. Link project Issues and PRs
from tasks.

Read [bootstrap](references/bootstrap.md) before the first use or when the
backlog is missing. Read [review](references/review-loop.md) to submit, return
or accept. Read [safeguards](references/safeguards.md) before any mutation, and
[recovery](references/recovery.md) after a restart or a missed notification.

For assigned work:

- Keep one task per independently assigned outcome, with `-l team:<team>`. Add
  `--project <repo>` for repository work. Use stable scope/role assignees,
  parent and dependency IDs, criteria, decisions and next action. The acceptor
  is named on the task and differs from the assignee.
- Record each human request and correction in the task, with its source and
  route, time and words, instead of rewriting the original agreement. A
  changed criterion invalidates an earlier submission.
- Call `backlog` plainly: change into the board folder, then run it. Each
  create or edit commits itself; do not commit task edits by hand. If an edit
  was not committed, stop and report. Use `git -C "$HOME/backlog"`.
- Board status is a view, not proof. A checked box, a status edit or a
  notification cannot accept work; only a recorded decision bound to a
  submission can.
- A task decision does not authorize execution or discharge unrelated mail.
  Notify through PanePals; the backlog is not a mailbox.
- Report any guarantee this Skill cannot enforce instead of relaxing it.
