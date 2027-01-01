# Bootstrap and scope

Identify the pinned Backlog.md executable and check that it reports 2.1.1
from outside any board with `BACKLOG_CWD` unset. Use that same executable
for each command in this guide.

## 1. Place

Use one isolated home and `$HOME/backlog` per trust boundary. Before reading
or writing, check that the home, board and any `BACKLOG_CWD` agree with the
intended domain. Stop on a mismatch. Labels cannot isolate private records.

Backlog.md itself reads `BACKLOG_CWD`: when it is set, `backlog` uses that
folder, even if the current folder is another one; otherwise it uses the current
folder. When multiple repositories or sessions share one verified board,
consider setting `BACKLOG_CWD` to its absolute repository root in their common
launch environment. For example, in zsh's `.zshenv`:

```sh
export BACKLOG_CWD="$HOME/backlog"
```

Keep this setting scoped to the sessions that share that board. Sessions using
separate boards keep their own board selection.

If `BACKLOG_CWD` is unset, change into the verified root of the board selected
for the session, such as `$HOME/backlog` for the default board. Backlog.md then
starts from the current folder, looks upward for the board's configuration, and
otherwise falls back to the Git top level. Directory ancestry helps locate
sessions but grants no authority. Do not depend on ghq.

For first setup, use a new or empty directory. Before `git init`, check that
it is outside every other repository.

```sh
mkdir -p "$HOME/backlog"
git -C "$HOME/backlog" rev-parse --show-toplevel
```

On first use the second command must FAIL ("not a git repository"). If it
succeeds, stop: either the directory is already this backlog (its top level is
`$HOME/backlog` itself; skip initialization, see the next section) or it is
inside another repository and must not be used. In the second case remove the
empty directories you just created, deepest first, with `rmdir` (it refuses a
non-empty one). Never initialize or commit in an enclosing project repository.

## 2. Verify the board before using the CLI

Before every command, identify its effective board from the working directory,
`BACKLOG_CWD` and any `--project` selection. A matching `BACKLOG_CWD` is fine.
Run the examples on the verified single board. A workspace-wide command can
reach child boards. Verify the coordinator's cutover for every existing board
the command can reach, including a selected child.

Inspect the configuration and Git checkpoint without using Backlog.md. The
migration marker is `backlog_data_version: v2.0.2`. It records the data upgrade
independently of the CLI version. A board created with 2.1.1 can use the
recorded setup instead. Use the [read-only mode](#5-read-only-mode) if the
board, version or cutover is uncertain. A v2 command such as `backlog task list`
can upgrade a v1 board automatically. Follow the staged cutover in the
[upstream migration guide][migration].

On a verified board, start with `backlog agent-instructions` and the bundled
command help. Use this Skill for the shared board and PanePals workflow.
Keep first-use migration checks separate from ordinary task reads.

## 3. Initialize a new board

Before `init`, verify that the effective target is the confirmed new or
empty directory. Use no project override.

```sh
git -C "$HOME/backlog" init -b main
cd "$HOME/backlog"
backlog init <name> --defaults --no-agent-instructions
```

Fresh `--defaults` omits `In Review`, sets `auto_commit` to `false` and
enables remote operations and active-branch checks. Set and verify the
following values in the generated configuration before creating or editing
records. Preserve upgraded boards' verified configuration and layout.

```yaml
statuses: ["To Do", "In Progress", "In Review", "Done"]
default_status: "To Do"
auto_commit: true
remote_operations: false
check_active_branches: false
filesystem_only: false
```

With `auto_commit: true`, each task create or edit commits itself, but `init`
and direct configuration edits do not. Commit the initial configuration
locally, with explicit paths. On a rerun, if
`$HOME/backlog` already is its own repository root with this configuration,
change nothing; preserve existing settings and report any difference instead of
overwriting it. Copy default policy or a sanitized config template only when
the corresponding file is absent.

## 4. Projects and labels

Use `-l team:<team>` when creating a task with a known team. Use `--add-label`
to add one label to an existing task. In v2, `projects` configures child
backlog paths in a workspace. Use `backlog workspace list --json` to verify a
mounted project's key before selecting it with `--project`. Use `--project .`
for records in the verified workspace root. Team and migrated category labels
are metadata. Quote record paths with spaces.

## 5. Read-only mode

Use `git` and plain file reads when the board or pinned CLI is unavailable,
its scope is uncertain, or the cutover has yet to be verified. Inspect the
configured task, completed and archive paths as needed. Preserve all files
and report any gap.

## 6. Keep private data private

Generic team policy and a sanitized template may live in public dotfiles.
Actual records, evidence, identities and remote configuration stay private. A
remote backup, if any, is user-managed and never on the write path.

## 7. Scope

Agents stay in their source checkout. To read, change into the board in its own
step, `cd "$HOME/backlog"`, then run `backlog task list --plain`,
`backlog task view <id> --plain` or the same with `--json`. These work from the
board folder or any folder below it; from anywhere else `backlog` finds no
project unless `BACKLOG_CWD` names the board. Write the same way, from the board
folder: each create or edit commits itself. Address Git with
`git -C "$HOME/backlog"`. One backlog is shared across tmux sessions, roles and
project worktrees; one agent may own several tasks.

## 8. Check the setup

After verifying a fresh setup or completed cutover, check the board:

- `git -C "$HOME/backlog" log --oneline` shows the configuration commit and,
  after the first task, a create commit for it (`Create task <id>`). Each later
  edit adds an `Update task <id>` commit.
- `backlog task list --plain` runs without an error; "No tasks found." is
  normal on a new board.
- `backlog doctor` reports no duplicate IDs, self-referential dependencies or
  dependency cycles.
- `git -C "$HOME/backlog" status --porcelain` is empty.

[migration]: https://github.com/MrLesk/Backlog.md/blob/v2.1.1/MIGRATING-TO-2.0.md
