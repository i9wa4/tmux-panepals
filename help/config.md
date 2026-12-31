# config — file-first workspace topology

The active workspace commands read one
PANEPALS.md. Default path:

```sh
$XDG_CONFIG_HOME/panepals/PANEPALS.md
~/.config/panepals/PANEPALS.md when XDG_CONFIG_HOME is unset
```

At the upgrade, rename an existing lowercase `panepals.md` to `PANEPALS.md`
and `heartbeat.md` to `HEARTBEAT.md` in the same XDG directory. On a
case-insensitive filesystem, rename through a distinct temporary name.
For Home Manager, update both the declared source and destination before
applying the new generation during the approved cutover.

For scheduled local reminders, create `HEARTBEAT.md` beside the team
configuration. Omitting that file disables heartbeats. This example uses
no external tools.

```markdown
---
interval: 15m
---

現在の作業状況を報告してください。
```

All panes use the same configuration file.
The two cache-only status getters ignore config selection.
Relative paths and a relative XDG_CONFIG_HOME fail closed. Configuration is
reread by each invocation; no daemon restart is needed for these commands.

The file-first reader uses a bounded regular Markdown file and a strict
Mermaid subset in the `edges` section. `---` declares a bidirectional local
edge. Role headings with backtick names and nodes in the graph define roles.
One `command_approver_node` class may select an execution reviewer;
`interface_node` marks an interface role. Missing or ambiguous configuration
does not authorize mail or command execution.

Example syntax (not a recorded run):

````markdown
## `edges`

```mermaid
graph LR
    coordinator --- builder
    coordinator --- reviewer
    class reviewer command_approver_node
```
````

Only this Markdown topology configures the commands. State uses the
absolute XDG_STATE_HOME or HOME/.local/state.

The virtual external contact defaults to `owner`. To rename it, change both
occurrences in the edges block. Only the interface can contact this node.

```mermaid
graph LR
    owner --- coordinator
    class owner external_node
    class coordinator interface_node
```

See `panepals help external` for the fixed mailbox.

Optional YAML presets define ordered columns of agent role/command panes and
title-only interactive shell panes. A shell title is not a communication role.
Only explicit launch-agents executes those commands; --list and --dry-run are
inert. See help launch-agents and `panepals help launching`.

## 1. Builtin standard team and complete overrides

Configuration commands select `panepals/PANEPALS.md` below absolute
`XDG_CONFIG_HOME`, or below `$HOME/.config` when XDG_CONFIG_HOME is empty.
If that path has no directory entry, the binary uses the embedded
standard team. A custom file replaces all default roles, routes, policy and
catalogs. An unreadable, malformed, non-regular or dangling-symlink entry
is an error. Valid Nix-managed symlinks remain supported.

No default file is copied to the configuration directory. Binary upgrades
therefore update builtin policy and HelpDocs together. Archives preserve their
original rendered bytes/digest; upgrades never rerender old mail. Generated
archives identify authored policy SHA256 and, for builtin policy, bundle ID.
Cached scope records identify the selected file/default and fingerprint; they
use the original registered source even if a status collector has another HOME.
A selected default appearing as a file during delayed approval is a source
change, never permission to switch or execute.

Inspect the exact installed default without selecting or modifying it:

```sh
panepals help config default
```

To customize, copy the complete example to the automatic location and edit
it. This example selects a dedicated absolute configuration directory and
refuses to overwrite an existing destination.

```sh
export XDG_CONFIG_HOME=/absolute/config-directory
mkdir -p "$XDG_CONFIG_HOME/panepals"
(set -C; panepals help config default > "$XDG_CONFIG_HOME/panepals/PANEPALS.md")
```

A complete custom file may explicitly direct a role/common section to read an
installed Skill selected by `skill_path`.
The binary never silently adds builtin workflow policy/catalogs to a custom
file.

## 2. Embedded examples

Use `panepals help config default` for the standard team and
`panepals help config heartbeat` for a sample reminder. Both print the
embedded Markdown without reading local configuration or contacting tmux.
An external adapter can deliver the reminder as ordinary incoming mail.
