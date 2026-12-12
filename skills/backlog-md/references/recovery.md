# Recovery after a restart

Answer "what was I doing, what changed, and what would prove this is done?"
without the old conversation. There is no pane restart step: recovery works
from the board alone.

1. Resolve `"$BACKLOG_ROOT"` as in the bootstrap. If the board is missing, is
   not its own repository, or `backlog` is missing or not 1.57.4, use the
   read-only mode there and write nothing.
2. Change into the board folder: `cd "$BACKLOG_ROOT"`.
3. List your assigned tasks that are not Done, and the submissions that wait for
   you as acceptor: tasks In Review whose latest `review/<task-id>/<n>` tag has
   no decision tag. Use `backlog task list --plain` (checked with Backlog.md
   1.57.4 via the pinned nix run) and
   `git -C "$BACKLOG_ROOT" tag --list 'review/*'`. In read-only mode, read the
   task files under `all-projects/tasks/` with `cat`.
4. For each, read the task in full, its parent and dependency tasks, the latest
   human correction recorded in it, the acceptance criteria, the notes on
   decisions and failed attempts, and the next action.
5. Check `git -C "$BACKLOG_ROOT" status --porcelain` for an interrupted write
   before continuing. A modified or staged task file is an edit that was not
   committed: report it; do not commit it by hand.
6. List outstanding PanePals replies separately; the backlog does not replace
   mail. A missed notification is recovered from the tags, not from memory.
7. Review child deliverables before accepting an integrated parent outcome.

Check a recovery with a fresh context, for example a fresh subagent given only
the board: it should name the same next action for each task.

Recall of earlier mail stays read-only and belongs to the records Skill.
