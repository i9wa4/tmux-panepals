# Optional agent-team presets

`launch-agents` expands one explicitly selected preset into a new tmux window in
the invoking session, or into a dedicated session when no invoking pane is
available, and exits. Ordinary manually started consoles remain supported.
Reading configuration, sending mail, POP, and refreshing status never launch
consoles. There is no daemon, startup role message, PING, supervisor, or respawn
loop.

## 1. Configuration and preview

The default `panepals.md` contains startup commands in its YAML `presets`,
alongside routing edges and Markdown cooperation policy in the same file. Each
preset has ordered `columns`, each containing top-to-bottom `panes`. An agent
pane has an existing `role` and explicit shell `command`. A title-only pane has
a unique non-role `title` and no command; it starts an ordinary interactive
shell and is not a mail recipient. A role appears at most once in a preset;
different presets may reuse it. At least one role pane is required. Limits are
32 presets, 8 columns, and 64 panes per preset. Unknown nested keys and invalid
roles, titles or commands are rejected. Commands are not rendered into
recipient policy or evaluated by config readers.

```sh
panepals launch-agents --list
panepals launch-agents dev --dry-run
panepals launch-agents env-a --dry-run
```

Listing and previewing presets leave tmux and state untouched. From the pane
and team directory you plan to use, `--dry-run` shows the exact commands and
the proposed cwd, socket and session. `window_session` gives the native ID of
the session that would receive a new window. Remove `--dry-run` to launch.

## 2. Cwd, server, configuration, and shell

`TMUX` supplies the tmux server. A verified `TMUX_PANE` selects a new window in
that pane's session. Invalid context or pane identity fails before mutation.
With a valid server context and no pane, the launcher derives the dedicated
session name from the preset and workspace.

Each agent pane gets a pane-local `@panepals_role` from the preset's `role`.
A display title change preserves that role. Title-only panes get no option.
Without an option, discovery uses the pane title. Within a session and
workspace, the lowest numeric live pane ID for each role wins.

Every new pane opens in the invocation directory, resolved within `HOME`.
Its canonical HOME-relative path identifies the workspace.

The consoles inherit **`PANEPALS_CONFIG`**, the absolute selected config
path. Operational CLI selection is explicit `--config`, then that inherited
variable, then `$XDG_CONFIG_HOME/panepals/panepals.md` (or the HOME
default). The existing server's global environment is unchanged. A child command
that clears its environment must preserve the variable or pass `--config`
itself. Both status getters remain cache-only and ignore config selection.

The existing server's `default-shell` is used; on a new server, `SHELL` or
`/bin/sh` is used. Supported shell validation is shared with command execution.
Every pane starts an interactive login shell (`shell -il`). A title-only pane
stays at the prompt. In a role pane the shell runs the configured command
once, after normal startup. When the agent exits or Ctrl-C stops it, the same
shell is available for another command. Type `exit` to close the shell.
Explicit `exec` or `exit` in a custom command still replaces or exits the
shell. Omit those when you want to return to the prompt.

Write simple commands as plain YAML scalars. Keep quotes needed by the shell,
as in `command: claude --model "opus[1m]"`. Quoted YAML and multiline commands
remain supported.

The launcher passes the source through a temporary pane environment variable
and queues one fixed line of shell input. The shell unsets
`PANEPALS_LAUNCH_COMMAND` before running the source. Command text stays out
of the simulated keystrokes. Startup scripts must leave terminal input for
the shell. PanePals never approves a project's `.envrc` or adds provider flags.

## 3. Outcomes and ownership

The launcher first creates inert native panes, establishes cwd, pane titles,
inherited config and normal verified workspace ownership, and only then starts
ordinary shells and declared role commands. It then refreshes registered
configuration provenance against a live role's post-start pane PID. A title-only
shell is not registered as a communication role. The first pane is focused. JSON
reports server, session, window and pane IDs. For roles, `started` means tmux
accepted the shell launch and initial input. It does not confirm execution,
authentication or readiness. A live role pane can be at a shell prompt.

A nonblocking OS advisory lock serializes setup for one canonical workspace.
Repeated targets, existing dedicated target sessions, live/unverified workspace
owners, and existing configured role panes are refused. Scoped private receipts
under the normal state root record each attempt; logs are retained until the
user deletes them. Existing state-root mode 0755 is accepted; children remain
private.

An ordinary error or interrupt removes only a newly created session or window
whose native server incarnation, IDs, and unpredictable ownership token still
match. Borrowed servers, sessions and unrelated windows remain alive. Already
started commands may have irreversible effects; closing their panes does not
undo those effects or guarantee that detached descendants have stopped. The
output and receipt report partial/uncertain starts and any cleanup that could
not be verified. Those targets are never automatically replayed. Only a recorded
pre-command failure with verified removal permits a subsequent explicit attempt
at that target. A killed launcher can leave resources and uncertain receipts;
inspect them manually. There is no force-unlock, automatic repair, or lifecycle
registry.

## 4. Verification

Native Go tests create isolated servers from the launcher, then drive the shared
deterministic terminal fixture through receiver-owned POP, full Markdown
reading, correlated replies, and execution approval. Additional tests cover
quoting, non-default config continuity, concurrent setup, native collisions,
cancellation, lost creation responses, and partial starts without replay. They
use no model credentials or live user sessions. See
[contributor checks](https://github.com/i9wa4/tmux-panepals/blob/main/CONTRIBUTING.md).

## 5. Builtin presets

When no automatic user configuration exists, `launch-agents --list` lists three
presets from the embedded default `panepals.md`:

- `dev`: the original two equal-width columns, with a focused `editor` shell
  on the left and one `agent` role on the right. Only the right pane runs the
  original explicit Codex command. `editor` is a native title, not a message
  recipient.
- `env-a`: Codex coordinates, runs the primary builder and leads review.
  Claude runs the alternate builder and peer review.
- `env-b`: Claude coordinates, runs the primary builder and leads review.
  Codex runs the alternate builder and peer review.

Both teams use Codex Luna for messaging and command approval. Both clients
must be available. The presets assign roles and do not enforce usage quotas.

The original VDE `dev` uses `current-window`; PanePals creates a new window in
the verified invoking session, or a dedicated session with valid `TMUX`
context but no `TMUX_PANE`. It never rewrites an arbitrary existing window.
Preview with `--dry-run` to inspect the exact declared commands.
All presets are in that one default file;
no separate preset configuration is needed. A custom `panepals.md` remains a
complete replacement. See `help config` to inspect/export the default and
`skill panepals-send-message` for first contact.
