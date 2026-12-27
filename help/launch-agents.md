# launch-agents — expand one explicit agent-team preset, then exit

```sh
panepals launch-agents <preset> [--config /absolute/panepals.md] [--dry-run]
panepals launch-agents --list [--config /absolute/panepals.md]
```

YAML presets contain ordered columns. Agent panes have existing role/command
pairs; a title-only pane has a unique non-role title and no command, and starts
an ordinary interactive shell. It is not a mail recipient. All presets are
validated before tmux mutation. --list and --dry-run are inert: no commands,
tmux creation, state registration or persistent logs. Commands are explicit
user shell source, not words to split or message policy.

Each agent pane gets a pane-local `@panepals_role` from the preset's `role`.
A display title change preserves that role. Title-only panes get no option.
Without an option, discovery uses the pane title. Within a session and
workspace, the lowest numeric live pane ID for each role wins.

Launch uses the current working directory and the server in `TMUX`. The
directory must resolve within `HOME`. From a verified `TMUX_PANE`, it creates a
new window in that pane's session. With a valid `TMUX` context and no pane, it
derives a dedicated session name from the preset and workspace. Launch refuses
an existing dedicated target or live workspace owner. Columns are left-to-right
and panes are top-to-bottom.

Run `--dry-run` from the pane and directory you plan to use. The JSON `plan`
shows the directory, socket, session name, and the native session ID in
`window_session` when a new window would open there. It also shows the
configured commands. Listing presets with `--list` works outside tmux.

Only the new window or session and its panes are created. Native titles, cwd and
config continuity are established before role commands. The first pane is
focused. The existing server's default-shell (or SHELL, then /bin/sh for a new
server) starts an interactive login shell in every pane. A role command
runs once in that shell. After the agent exits or Ctrl-C stops it, use the
same prompt to restart it or run another command. Type `exit` to close the
shell. A custom command that uses `exec` or `exit` can replace or end it.
A title-only pane receives no command. See `help launching` for startup
requirements and YAML quoting.

With a custom file, new consoles inherit PANEPALS_CONFIG as its absolute
routing/policy selection. With the builtin team, it is explicitly empty and
XDG_CONFIG_HOME retains the selected automatic location, overriding stale server
values without creating a default file. Operational CLI precedence is explicit
--config, this inherited
selection, then the normal XDG/HOME default. Commands which clear inherited
environment must preserve it or pass --config. Both status getters remain
cache-only and ignore configuration selection. No generated config is needed.

There is no initial role message, PING, synthetic mail, supervisor or respawn
loop. For role panes, `started` reports that tmux accepted the initial input.
A live pane can be at a shell prompt. Verify agent readiness separately.

One nonblocking workspace setup lock and scoped ownership receipts prevent
concurrent/repeated starts. A prior/uncertain started target is never replayed;
inspect its outcome and deliberately choose a new target for a new launch.
Partial failure cleans only positively owned new resources. Commands already
started may have irreversible effects; stopping panes does not undo them.
A killed launcher may leave resources/uncertain receipts: no force-reset,
force-unlock or automatic repair is provided.

With an absent automatic user configuration, the standard `dev` preset provides
an `editor` shell on the left and the `agent` role with its original explicit
Codex command on the right. The original VDE `current-window` setting maps to
a new window in the verified invoking session, or a dedicated session with
valid `TMUX` context but no `TMUX_PANE`; no existing window is modified.
The same default `panepals.md` contains
`env-a` and `env-b`, each with two columns of four and three roles.
Use `--dry-run` to inspect the selected commands.
Custom presets and both clients remain supported. Inspect `help config` before
exporting a complete custom configuration.
