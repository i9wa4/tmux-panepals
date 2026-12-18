# launch-agents — expand one explicit agent-team preset, then exit

```sh
panepals launch-agents <preset>
```

YAML presets contain ordered columns. Agent panes have existing role/command
pairs; a title-only pane has a unique non-role title and no command, and starts
an ordinary interactive shell. It is not a mail recipient. All presets are
validated before tmux mutation. Review the `presets` section of the selected
`panepals.md` before running its declared shell commands. To read the builtin
file, run `panepals help config default`.

Pass exactly one preset name. The command uses the current working directory
and the tmux server identified by `TMUX`. The directory must resolve within
`HOME`. A verified `TMUX_PANE` selects a new window in that pane's session.
If `TMUX_PANE` is unset and `TMUX` is valid, the command derives a dedicated
session name from the preset and workspace. Invalid tmux context or pane
identity causes the command to fail. Launch refuses an existing dedicated
target or live workspace owner. Columns are left-to-right and panes are
top-to-bottom.

Only the new window or session and its panes are created. Native titles, cwd and
config continuity are established before role commands. The first pane is
focused. The existing server's default-shell (or SHELL, then /bin/sh for a new
server) loads interactive/login initialization. A title-only pane runs that
shell with no declared command. First-prompt-only hooks are not promised;
use an explicit environment-loader command when needed. No private state of an
already running shell is copied. No model credentials or bypass flags are added.

With a custom file, new consoles inherit PANEPALS_CONFIG as its absolute
routing/policy selection. With the builtin team, it is explicitly empty and
XDG_CONFIG_HOME retains the selected automatic location, overriding stale server
values without creating a default file. Launch reads `PANEPALS_CONFIG` first,
then the normal XDG/HOME path and the builtin fallback. Mail and execution
commands can also select config with their own `--config` option. Commands
which clear inherited environment need to restore their configuration
selection. Both status getters remain cache-only.

There is no initial role message, PING, synthetic mail, supervisor or respawn
loop. Successful exit leaves the team alive; created processes are not proof of
authentication or readiness. Ordinary manually/external-launched agents work.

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
a new window in the invoking session. The same default `panepals.md` contains
vde-layout's `env-a` and `env-b`, two columns of four and three roles with
their original client, model, effort and permission arguments. See
`panepals help config` to select a complete custom configuration.
