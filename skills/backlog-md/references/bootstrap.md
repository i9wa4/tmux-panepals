# Bootstrap and scope

Every Backlog.md command and setting below was checked with Backlog.md 1.57.4
via the pinned nix run, in a throwaway folder outside every repository. Agents
call `backlog` plainly. Confirm with `backlog --version`, and with
`backlog <command> --help` before relying on a flag.

## 1. Place

Use one isolated home and `$HOME/backlog` per trust boundary. Before reading
or writing, check that the home, board and any `BACKLOG_CWD` agree with the
intended domain. Stop on a mismatch. Labels cannot isolate private records.

Backlog.md itself reads `BACKLOG_CWD`: when it is set, `backlog` uses that
folder, even if the current folder is another one; otherwise it uses the
current folder. Set `BACKLOG_CWD=$HOME/backlog` as an environment variable (the
agents' environment does this; the user does not need to set it by hand), and
`backlog` acts on `$HOME/backlog` from any folder. If `BACKLOG_CWD` is unset,
change into `$HOME/backlog` before running `backlog`: it then starts from the
current folder, looks upward for the board's configuration, and otherwise falls
back to the Git top level. Directory ancestry helps locate sessions but grants
no authority. Do not depend on ghq.

The directory must be new or empty. Create it, then check that it is not inside
another repository, before `git init`:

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

## 2. Initialize on first use only

Backlog.md steps (checked with Backlog.md 1.57.4 via the pinned nix run):

```sh
git -C "$HOME/backlog" init -b main
cd "$HOME/backlog"
backlog init <name> --defaults --integration-mode none \
  --check-branches false --include-remote false --auto-open-browser false \
  --backlog-dir all-projects
```

The board lives in `all-projects/` (created with the first task) and the
settings in `backlog.config.yml` at the root. Keep the generated file and set
the values below. The default of Backlog.md 1.57.4 has no `In Review` status and
has `auto_commit: false`, so this step changes those two; the other values were
already the defaults. For repository work, list each repository:

```yaml
statuses: ["To Do", "In Progress", "In Review", "Done"]
default_status: "To Do"
auto_commit: true
remote_operations: false
check_active_branches: false
filesystem_only: false
projects: ["<repo>"]
```

With `auto_commit: true`, each task create or edit commits itself, but `init`
and edits to `backlog.config.yml` do not. Commit the initial configuration
locally, with explicit paths. On a rerun, if
`$HOME/backlog` already is its own repository root with this configuration,
change nothing; preserve existing settings and report any difference instead of
overwriting it. Copy default policy or a sanitized config template only when
the corresponding file is absent.

## 3. Projects and labels

Omit project and team when unknown. Set `-l team:<team>` on assignment
and use `--project <repo>` for repository work. Backlog.md rejects a
project that is not in `projects:` ("Invalid project"). Add a new repository to
`projects:` first (for example `projects: ["project-a", "project-b"]`) and
commit `backlog.config.yml` with explicit paths. Task files are named
`task-<n> - <title>.md` under `all-projects/tasks/`; the names contain spaces,
so quote every path.

## 4. Read-only mode

Use it only when the board is missing, is not its own repository, or the
`backlog` command is missing or is not 1.57.4. Then read with `git` and `cat`
and write nothing. If `backlog` is not installed, the board stays readable with
`git` and plain file reads.

## 5. Keep private data private

Generic team policy and a sanitized template may live in public dotfiles.
Actual records, evidence, identities and remote configuration stay private. A
remote backup, if any, is user-managed and never on the write path.

## 6. Scope

Agents stay in their source checkout. To read, change into the board in its own
step, `cd "$HOME/backlog"`, then run `backlog task list --plain`,
`backlog task view <id> --plain` or the same with `--json`. These work from the
board folder or any folder below it; from anywhere else `backlog` finds no
project unless `BACKLOG_CWD` names the board. Write the same way, from the board
folder: each create or edit commits itself. Address Git with
`git -C "$HOME/backlog"`. One backlog is shared across tmux sessions, roles and
project worktrees; one agent may own several tasks.

## 7. Check the setup

After a first setup, or when unsure, run these from the board folder. The
output was checked with Backlog.md 1.57.4 via the pinned nix run:

- `git -C "$HOME/backlog" log --oneline` shows the configuration commit and,
  after the first task, a create commit for it (`Create task <id>`). Each later
  edit adds an `Update task <id>` commit.
- `backlog task list --plain` runs without an error; "No tasks found." is
  normal on a new board.
- `backlog doctor` reports no duplicate IDs, self-referential dependencies or
  dependency cycles.
- `git -C "$HOME/backlog" status --porcelain` is empty.
