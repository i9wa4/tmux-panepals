# ![PanePals](docs/brand/panepals-logo.svg)

A toolkit for autonomous AI agents to collaborate as pen pals in tmux.
[Why an envelope?](docs/brand/)

```mermaid
flowchart TB
    human[You: objective and criteria] --> entry[Human-facing agent]
    subgraph team[Your existing tmux consoles]
        entry -->|delegate| builder[Build]
        entry -->|request review| reviewer[Review]
        builder -->|results and evidence| entry
        reviewer -->|findings| entry
    end
    entry -->|reconciled result| human
    builder -.-> mail[(Readable Markdown mail)]
    reviewer -.-> mail
```

Keep your clients, models and tool permissions. PanePals supplies explicit
routes, durable delivery, input notifications and correlated replies. Delivery
does not prove task completion; agents reconcile results against your objective.

Our goal is to help you
[delegate work without giving up control](docs/design/project-direction.md).
You should be able to change your mind, switch agents and step away, then
judge the result without retracing every conversation.

## 1. Configure the organization

```mermaid
flowchart TB
    config[panepals.md] --> policy[Routes + role policy]
    policy --> manager[Manager / interface]
    manager --- builder[Builder]
    manager --- review[Reviewer]
    builder --- approval[Approver]
    manager <-->|direct route| child[Child interface]
    child --> childworker[Child builder]
```

Use the embedded standard team without a configuration file, or customize
the whole organization in one file. Artifact review and command approval are
different roles; review coordinates decisions and is not an OS sandbox.
Direct parent/child routes use live interface panes in distinct nested
workspaces. The nearest live interface blocks shortcuts to more distant teams.
The configuration reference defines the supported fields.

## 2. Small commands, durable files

```mermaid
flowchart TB
    config[panepals.md: routing and policy] --> cli[Finite PanePals CLI]
    consoles[Existing Codex / Claude / local consoles] -->|tools| cli
    cli -->|commit and claim| files[(Mail, receipts and captures)]
    cli -->|text hint and Enter| consoles
    files --> cache[Saved server snapshot]
    cache --> getters[Read-only JSON / status line]
    external[Optional external adapter] <-->|provisioned file channel| cli
```

Transport uses native tmux panes and ordinary files, without model APIs.
Optional [`launch-agents`](help/launching.md) creates one declared team and
exits. Each role runs its first command in an interactive shell. When the agent
exits, the prompt remains available in the same pane. The launcher sends no
initial role message and runs no supervisor. External services own their
adapter and activation.

```mermaid
---
config:
  sequence:
    actorMargin: 20
    width: 95
---
sequenceDiagram
    participant A as Sender
    participant P as PanePals
    participant B as Recipient
    A->>P: send-heredoc<br/>--to role
    P->>B: Durable inbox<br/>+ input hint
    B->>P: pop
    P-->>B: Archive path
    Note over B: Read whole file<br/>through EOF
    B->>P: send-heredoc<br/>--to claimed request ID
    P-->>A: Exact reply<br/>+ input hint
```

Messages carry the recipient's instructions and contacts. Requests carry an
exact reply command; replies guide a fresh named request if more work is needed.
Notification uncertainty leaves committed mail intact. Logs remain until you
delete them.

## 3. Install and try

Requires tmux and an agent console able to run shell tools. To install with Go
(the version specified in [go.mod](go.mod)):

```sh
go install github.com/i9wa4/tmux-panepals/cmd/panepals@latest
```

Without Go, download a prebuilt macOS or Linux archive (`amd64` or `arm64`)
from the [GitHub Releases](https://github.com/i9wa4/tmux-panepals/releases)
page and put `panepals` on your `PATH`. This README tracks `main` and can be
ahead of the latest release. Consult installed Help for that version.

With Nix, run `nix run 'github:i9wa4/tmux-panepals#prebuilt' -- version`
to use the release pinned on main after publication. The default package
builds from source. For an exact tag, run
`nix run 'github:i9wa4/tmux-panepals/vX.Y.Z' -- version`.

With `go install`, add Go's install directory (`GOBIN`, or `GOPATH/bin` when
`GOBIN` is unset) to your consoles' `PATH`. Then check the installed version:

```sh
panepals version
```

Client installation, authentication and sandbox settings remain yours.

The binary includes CLI Help. Install complete [Skill packages](skills/) in a
trusted Skill directory for guided workflows. See [Skill setup](help/skills.md).
Native mail supports repeated `--skill <name>` options. Follow the JSON
`instruction` from `pop` to load any outstanding Skills before reading the
message. See [POP](help/pop.md) for the three possible results.

The [builtin standard team](config/panepals.md) includes these startup presets:

| Preset  | Consoles and layout                                            |
| ------- | -------------------------------------------------------------- |
| `dev`   | Two equal columns: focused `editor` shell and one `agent` role |
| `env-a` | Codex coordinates, builds and leads review in a mixed team     |
| `env-b` | Claude coordinates, builds and leads review in a mixed team    |

The `dev` preset runs no editor command; its agent uses the original explicit
Codex command. Preview the exact commands before choosing a preset:

```sh
panepals launch-agents --list
panepals launch-agents dev --dry-run
panepals launch-agents env-a --dry-run
```

Run the preview from the tmux pane and directory you plan to use. It shows the
current directory and target session. Remove `--dry-run` to create the team in
a new window of that session.
Inspect the builtin `panepals.md` with
`panepals help config default`.
Read `help config` to export a custom copy and select it.

Follow the [first exchange](help/quickstart.md) and
the [configuration reference](help/panepals-md.md) to choose roles and routes.

### 3.1. Assign a pane role manually

`launch-agents` sets the pane-local tmux option `@panepals_role` from each
preset's `role` in `panepals.md`. No extra configuration is needed. To assign
a configured role to a manually started pane, find its ID, set the option
and check it. Replace `%3` and `builder` with your pane and role.

```sh
tmux list-panes -s -F '#{pane_id} #{@panepals_role} #{pane_title}'
tmux set-option -p -t %3 @panepals_role builder
tmux show-options -p -v -t %3 @panepals_role
```

You can now change the display title without changing the role. To return to
title-based discovery, remove the option.

```sh
tmux set-option -p -u -t %3 @panepals_role
```

When live panes share a role in one session and workspace, the lowest numeric
pane ID wins (`%2` before `%10`). Assigning a role does not grant a route or
transfer an approval. Keep role options local to individual panes.

### 3.2. Restore pane roles after a restart

Use PanePals in one tmux server at a time per machine. You can run other
tmux servers alongside it. Within the active server, each workspace belongs
to one live session. After a restart, the first session to open the workspace
takes ownership automatically. Unread mail stays in the workspace.

If you use [tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect),
add these hooks to your tmux configuration. Make sure the tmux server can
find `panepals` on PATH. Keep the single quotes.

```tmux
set -g @resurrect-hook-post-save-layout 'panepals save-roles'
set -g @resurrect-hook-pre-restore-pane-processes 'is_restoring_from_scratch && panepals restore-roles "$(last_resurrect_file)"'
```

1. Reload your configuration. Press the tmux prefix, then `Ctrl-s` to save.
   Earlier snapshots have no role data.

2. After restarting tmux, start with one pane. Press the prefix, then
   `Ctrl-r` to restore using the default bindings.

3. Check the restored roles and display titles:

   ```sh
   tmux list-panes -a -F '#{pane_id} #{@panepals_role} #{pane_title}'
   ```

The hooks work for both manual and launched roles. tmux-resurrect restores
the layout and titles. PanePals sets roles before the clients start, even
when pane IDs change. See the [matching rules](help/restore-roles.md).

All panes use the shared `$XDG_CONFIG_HOME/panepals/panepals.md` (default
`~/.config/panepals/panepals.md`) or the built-in team if the file is absent.
Set `@panepals_role` on the interface pane to receive the first parent or
child message without a registration `pop`, including after a restart.

### 3.3. Repository layout

The repository mirrors the installed interface:

```text
help/*.md                 CLI usage, configuration and communication specs
skills/<name>/SKILL.md   complete canonical Skill source
skills/<name>/references/ and scripts/  required portable dependencies
config/                  bundled configuration assets
docs/                    design, research, development and validation
testdata/                test-only fixtures
```

## 4. Guides and references

- [Quickstart and operations](help/quickstart.md):
  setup, mail, observations and troubleshooting.
- [Configuration reference](help/panepals-md.md):
  anatomy, examples and exact supported fields.
- [CLI contract](help/cli-spec.md) and `panepals help`: command inputs
  and outputs.
- [Result guidance design](docs/design/1007-result-guidance.md): the
  `instruction` text that command results carry, and its rules.
- [Command review](help/execution.md),
  [server status](help/server-status.md), and
  [external file integration](help/external.md).
- [Canonical Skills](skills/) include the procedure and its resources.
- Core Skills: `panepals-send-message` and `panepals-records`
  ([Skill tiers](docs/design/skill-tiers.md)).
- Optional Skills: `subagent-review`, `development-workflow`, `stay-lazy`,
  `git-github-operations`, `create-pr-review-comment`, `backlog-md` and
  `tmux-operations`.
- [Skill use](help/skills.md),
  [records](skills/panepals-records/references/records.md), and
  [review](skills/subagent-review/references/report.md): installed package usage
  and portable procedures.
- [Historical migration inventory](docs/design/standard-team-migration.md):
  source decisions and verification boundaries before the six-Skill layout.
- [Contributing](CONTRIBUTING.md) covers development, tmux tests and
  evidence limits.
- [Releasing](RELEASING.md) covers tagging and publication.

This repository's [AGENTS.md](AGENTS.md) guides contributors. Your runtime
`panepals.md` configures your team; it is a separate instruction surface.
