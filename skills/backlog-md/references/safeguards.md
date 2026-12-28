# Safeguards

## 1. Writes commit themselves

Run `backlog` from the board folder (change into it in its own step). With
`auto_commit: true`, each task create or edit commits only that task file; a
title change commits the old and the new path. Do not commit task edits by hand.
Keep writes few and deliberate; reads with `--plain` or `--json` are the
everyday form.

If an edit reports that the change was not committed (for a rename the message
reads "Task <id> was renamed, but committing the change failed"), the file is
already written but not committed. Stop and report it to your coordinator. Do
not commit it by hand and do not edit again on top of it.

## 2. Duplicate task IDs

`backlog task create` takes its own create lock and allocates the ID inside it,
so two creates at the same moment do not collide. A duplicate ID comes only from
a task file made by hand or on another branch. `backlog doctor` lists duplicate
IDs among the files it can see. Its `--fix` renames the duplicate task files,
which changes their IDs, and also moves archived tasks kept outside the archive
folder. Check the references it reports, then follow section 3 for the paths it
changed.

## 3. Scoped commits

Task edits commit themselves. Commit by hand only what Backlog.md does not
(`backlog.config.yml`, or the paths `doctor --fix` changed):

- Name the paths you changed and commit only those:
  `git -C "$HOME/backlog" add -- <paths>` then
  `git -C "$HOME/backlog" commit -m "<message>" -- <paths>`.
- Never `add -A`, `commit -a` or a bare commit. Unrelated edits stay uncommitted
  for their owner.
- Before the commit, check `git -C "$HOME/backlog" status --porcelain`. A path
  you did not touch, an unfinished merge or a stray lock means an interrupted or
  out-of-band edit: stop and report it instead of continuing.

## 4. Revision binding

Read the current revision with task, draft, document or decision view before
replacing content. Pass that value as `--revision` on the edit. Without the
flag, the CLI can overwrite newer text. A stale token causes the CLI to
refuse the write. Reread the record and check the intended change against
the new content before deciding whether to retry.

Read the current holder before assigning a task. If the CLI requires a
`--take-over` confirmation, including when the requested assignee already
holds the task, review the printed holder and obtain applicable authority
before confirming the transfer.

For documents, `backlog doc view <id> --json` returns schema 3,
`kind: document-view`, and `document.revision`. Then use
`backlog doc edit <id> --content "<updated text>" --revision <revision>`.
The edit prints text. Verify the persisted body with a new document view.
For a nested ordinary Markdown file, use its exact `./` path under the
configured document folder. Use the document ID for a managed record.

Use the Git commit of a submission for acceptance. A decision names the task
and the submitted hash. Compare the hash with the task
file's latest commit (`git log -1 --format=%H -- "<task file>"`). A stale or
duplicate decision after an edit, title change, return, reassignment or reopen
differs and is rejected. Commits that touch other tasks do not matter.

## 5. Interrupted writes

After an interruption, check `git -C "$HOME/backlog" status --porcelain`. A
modified or staged task file is an edit that was not committed: stop and report
it (section 1). Rerun a step only when the status is clean and the step did not
already commit. Finish or revert only the section 3 paths you changed.

## 6. Limits

This Skill does not prove who wrote a commit: every commit shows one Git
identity, so name the agent in the task. It does not stop a user with file
access from editing records, make direct file or Web UI edits safe, or make
parallel writers on different machines safe. State these limits when reporting.
