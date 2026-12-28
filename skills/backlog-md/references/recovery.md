# Recovery after a restart

Answer "what was I doing, what changed, and what would prove this is done?"
without the old conversation. There is no pane restart step: recovery works
from the board alone.

1. Verify the board, CLI and cutover using [bootstrap](bootstrap.md) before
   running the CLI. Use its read-only mode while anything is uncertain.
2. Change into the board folder: `cd "$HOME/backlog"`.
3. List your assigned tasks that are not Done, and the submissions that wait for
   you as acceptor: tasks whose status is In Review, which have no decision
   after their latest submission. Use `backlog task list --json`, or
   `backlog task list -s "In Review" --json`, without a result limit. Plain
   lists default to 50 results. If you use plain output, read every window
   with `--max-count` and `--skip` on an unchanged board. Get each submitted
   hash with `git -C "$HOME/backlog" log -1 --format=%H -- "<task file>"`.
   In read-only mode, use the paths in the verified board configuration.
4. For each, read the task in full, its parent and dependency tasks, the latest
   human correction recorded in it, the acceptance criteria, the notes on
   decisions and failed attempts, and the next action.
5. Check `git -C "$HOME/backlog" status --porcelain` for an interrupted write
   before continuing. A modified or staged task file is an edit that was not
   committed: report it; do not commit it by hand.
6. List outstanding PanePals replies separately; the backlog does not replace
   mail. A missed notification is recovered from the board, not from memory.
7. Review child deliverables before accepting an integrated parent outcome.

Check a recovery with a fresh context, for example a fresh subagent given only
the board: it should name the same next action for each task.

Recall of earlier mail stays read-only and belongs to the records Skill.
