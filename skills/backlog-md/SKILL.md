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

Read the [decision index](references/decision-index.md) for periodic review
and source checks when reusing prior decisions.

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
