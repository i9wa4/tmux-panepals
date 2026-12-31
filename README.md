# ![PanePals](docs/brand/panepals-logo.svg)

PanePals lets agents in tmux exchange requests, results and review findings.
Give a coordinator an objective, delegate work across existing sessions, and
get a response tied to the original request. Keep your clients, models and
tool permissions. PanePals handles the mail and routes. Agents decide when to
send a request, assess evidence and close the work.

The optional Slack route, scheduled heartbeat, and uppercase XDG filenames
`PANEPALS.md` and `HEARTBEAT.md` are still under review. Use the adapter
behavior and paths documented for your installed version.
[Current review]

```mermaid
---
config:
  theme: base
  themeVariables:
    primaryColor: whitesmoke
    primaryTextColor: midnightblue
    primaryBorderColor: slategray
    lineColor: slategray
    edgeLabelBackground: whitesmoke
---
flowchart TB
    You(["You"])
    SlackRequester["Slack"]
    subgraph Tmux["tmux"]
        subgraph RootSession["Root session"]
            RootInterface["Interface node"]
        end
    end

    You <-->|"Type directly into the AI agent's prompt"| RootInterface
    You <-.-> SlackRequester
    SlackRequester <-.->|"Inbound @mention / outbound new post via fixed webhook"| RootInterface

    classDef slack_ingress fill:lavender,stroke:slateblue,color:indigo
    classDef interface_node fill:aliceblue,stroke:steelblue,color:midnightblue
    classDef requester fill:whitesmoke,stroke:slategray,color:midnightblue
    class You requester
    class SlackRequester slack_ingress
    class RootInterface interface_node
    style RootSession fill:aliceblue,stroke:steelblue,color:midnightblue
    style Tmux fill:#F2FBF3,stroke:#1BB91F,color:darkgreen
    linkStyle 0 stroke:steelblue,stroke-width:2px
    linkStyle 1,2 stroke:slateblue,stroke-width:2px,stroke-dasharray:4 3
```

## 1. Configure the organization

Start with the embedded standard team or configure your own roles and routes.
Root, intermediate and child describe a session's place in the hierarchy.
Cross-session mail goes through the interface node in each session. The
`interface_node` setting selects the role that serves as that endpoint, such
as Coordinator. Builder, Reviewer and Approver are example assignments.

### 1.1. Example workspace hierarchy

For example, Home asks two GitHub owner sessions to coordinate a change across
their repository sessions. Home follows up on their results and records tasks
and decisions separately in Backlog.

```mermaid
---
config:
  theme: base
  themeVariables:
    primaryColor: whitesmoke
    primaryTextColor: midnightblue
    primaryBorderColor: slategray
    lineColor: slategray
    edgeLabelBackground: whitesmoke
    clusterBkg: whitesmoke
    clusterBorder: slategray
  flowchart:
    nodeSpacing: 18
    rankSpacing: 30
---
flowchart TB
    You(["You"])
    SlackRequester["Slack"]
    subgraph Tmux["tmux"]
        subgraph Bundled["Repo A1 expanded · verified bundled configuration"]
            direction LR
            agent <--> coordinator
            messenger <--> coordinator
            coordinator <--> builder
            coordinator <--> builder-alt
            coordinator <--> review-lead
            coordinator <--> approver
            builder <--> approver
            builder-alt <--> approver
            review-lead <--> review-peer
            review-peer <--> approver
            owner <-.-> coordinator
            class owner external_node
            class coordinator interface_node
            class approver command_approver_node
        end

        subgraph HomeSession["Home"]
            HomeInterface["~"]
        end
        subgraph BacklogSession["Backlog"]
            Backlog["~/backlog"]
        end
        subgraph OwnerSessionA["GitHub owner session A"]
            OwnerA["~/ghq/github.com/<br/>owner-a"]
        end
        subgraph OwnerSessionB["GitHub owner session B"]
            OwnerB["~/ghq/github.com/<br/>owner-b"]
        end
        subgraph OwnerSessionC["GitHub owner session C"]
            OwnerC["~/ghq/github.com/<br/>owner-c"]
        end
        subgraph RepoA1["Repo session A1"]
            A1["~/ghq/github.com/<br/>owner-a/repo-1"]
        end
        subgraph RepoA2["Repo session A2"]
            A2["~/ghq/github.com/<br/>owner-a/repo-2"]
        end
        subgraph RepoB1["Repo session B1"]
            B1["~/ghq/github.com/<br/>owner-b/repo-1"]
        end
        subgraph RepoB2["Repo session B2"]
            B2["~/ghq/github.com/<br/>owner-b/repo-2"]
        end
        subgraph RepoC1["Repo session C1"]
            C1["~/ghq/github.com/<br/>owner-c/repo-1"]
        end
        subgraph RepoC2["Repo session C2"]
            C2["~/ghq/github.com/<br/>owner-c/repo-2"]
        end
    end

    You <-->|"Type directly into the AI agent's prompt"| HomeInterface
    You <-.-> SlackRequester
    SlackRequester <-.->|"Inbound @mention / outbound new post via fixed webhook"| HomeInterface
    HomeInterface <-.-> OwnerSessionA
    HomeInterface <-.-> OwnerSessionB
    HomeInterface <-.-> OwnerSessionC
    HomeInterface <-->|"Tasks, decision records, OKF"| Backlog
    OwnerSessionA <-.-> RepoA1
    OwnerSessionA <-.-> RepoA2
    OwnerSessionB <-.-> RepoB1
    OwnerSessionB <-.-> RepoB2
    OwnerSessionC <-.-> RepoC1
    OwnerSessionC <-.-> RepoC2
    RepoA1 -.-|"Expanded view"| Bundled
    RepoA1 ~~~ RepoA2
    RepoB1 ~~~ RepoB2
    RepoC1 ~~~ RepoC2
    RepoA2 ~~~ Bundled

    classDef slack_ingress fill:lavender,stroke:slateblue,color:indigo
    classDef interface_node fill:aliceblue,stroke:steelblue,color:midnightblue
    classDef requester fill:whitesmoke,stroke:slategray,color:midnightblue
    classDef external_node fill:floralwhite,stroke:saddlebrown,color:maroon
    classDef command_approver_node fill:honeydew,stroke:seagreen,color:darkgreen
    class SlackRequester slack_ingress
    class You requester
    class HomeInterface,Backlog interface_node
    style HomeSession fill:aliceblue,stroke:steelblue,color:midnightblue
    style BacklogSession fill:aliceblue,stroke:steelblue,color:midnightblue
    style Tmux fill:#F2FBF3,stroke:#1BB91F,color:darkgreen
    linkStyle 10 stroke:saddlebrown,stroke-dasharray:6 3
    linkStyle 11 stroke:steelblue,stroke-width:2px
    linkStyle 12,13 stroke:slateblue,stroke-width:2px,stroke-dasharray:4 3
    linkStyle 14,15,16,18,19,20,21,22,23,24 stroke:slategray,stroke-width:2px
    linkStyle 17 stroke:steelblue,stroke-width:2px
```

In the overview, both branches lead from you to the interface node in the
root session. Blue double arrows carry local requests and responses. Dashed
purple arrows mark optional Slack entry.

In the workspace example, dotted arrows show the optional Slack route and
illustrative hierarchy. The dotted Expanded view connector has no arrowheads.
The blue double arrow links the Home and Backlog interface nodes.
Cross-session routes use the nearest active interfaces.
Only the expanded repository shows the bundled configuration. Its solid
lines are declared internal routes. Its brown dashed line joins the external
`owner` role to the `coordinator` interface. [Bundled graph]

[Bundled graph]: https://github.com/i9wa4/tmux-panepals/blob/4fdf3260305e8c50333eb0e38cd90baa3f29375c/config/panepals.md#L70-L86

Artifact review and native command approval are separate decisions. A review
can check an exact Git revision and its evidence. A command approver decides
whether a specific execution may proceed. The status graph reflects a saved
server snapshot. A delivered message or visible session alone does not
establish that work is complete. Private Backlog and OKF material remain in
the operator’s own tools.

[Current review]: https://github.com/i9wa4/tmux-panepals/pull/1385

## 2. Small commands, durable files

PanePals uses native tmux panes and ordinary files. An agent sends to a named
role, the recipient runs `pop` and reads the archived Markdown, and a reply uses
the exact claimed request ID. A notification can fail to appear even when the
mail is committed. Inspect [server status](help/server-status.md) or the mail
archive when you need to verify what happened.

Use your existing panes or open a configured team with
[`launch-agents`](help/launch-agents.md). The launcher starts the configured
roles and exits. The local workflow runs through tmux and the PanePals CLI.
See [Slack setup](docs/setup/slack.md) to configure the optional adapter.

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

Run the packaged release with
`nix run 'github:i9wa4/nix-overlay#panepals' -- version`.
To build an exact tag from source, run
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

The [builtin standard team](config/PANEPALS.md) includes these startup presets:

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
Inspect the builtin `PANEPALS.md` with
`panepals help config default`.
Read `help config` to export a custom copy and select it.

Follow the [first exchange](help/quickstart.md) and
the [configuration reference](help/panepals-md.md) to choose roles and routes.

### 3.1. Assign a pane role manually

`launch-agents` sets the pane-local tmux option `@panepals_role` from each
preset's `role` in `PANEPALS.md`. No extra configuration is needed. To assign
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

All panes use the shared `$XDG_CONFIG_HOME/panepals/PANEPALS.md` (default
`~/.config/panepals/PANEPALS.md`) or the built-in team if the file is absent.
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
- [Result guidance](help/messaging.md#1-result-guidance): handling command
  results.
- [Command review](help/execution.md),
  [server status](help/server-status.md), and
  [external file integration](help/external.md).
- [Canonical Skills](skills/) include the procedure and its resources.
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
`PANEPALS.md` configures your team; it is a separate instruction surface.
