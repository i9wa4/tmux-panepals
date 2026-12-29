# panepals.md format

This installed reference defines runtime configuration, independently of the
repository's contributor `AGENTS.md`. It is usable without a dotfiles checkout.
Policy is saved in each delivered archive, not injected on console startup.

## 1. Selection and anatomy

All panes use the shared file at
`$XDG_CONFIG_HOME/panepals/panepals.md` or
`$HOME/.config/panepals/panepals.md`. Relative selections fail; cwd does
not select a config. Both status getters read a saved cache and ignore
configuration. Symlinked config files, including Nix-managed ones, are
supported. Each invocation reads one bounded regular file; no TOML or overlay
chain applies.

| Place                   | Valid form / default                                  | Concrete effect and boundary                                                                |
| ----------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| YAML `skill_path`       | Optional path, list or selected path entries          | Adds ordinary Skill discovery metadata to recipient archives, not execution.                |
| YAML `interface_node`   | Optional existing role name                           | Designates the local interface; no implicit default. Mermaid designation is also supported. |
| YAML `presets`          | Optional named ordered columns/panes                  | Explicit `launch-agents` only; never evaluated by policy rendering or ordinary mail.        |
| H2 `edges`              | One Mermaid graph, supported subset below             | Validates allowed role routes and optional reviewer/interface designation.                  |
| H2 `common_template`    | Optional Markdown                                     | Cooperative instructions included for every intended recipient.                             |
| H2 role name            | Optional role Markdown; roles can also be graph nodes | Includes only the selected recipient's full role contract.                                  |
| H3 `role` inside a role | Optional Markdown summary                             | Supplies its short description in contact lists; absence supplies no invented summary.      |
| H2 `message_footer`     | Optional Markdown with supported substitutions        | Additional ordinary-mail reply guidance; fixed typed execution guidance takes precedence.   |

All three reserved H2 names (`edges`, `common_template`, `message_footer`)
remain sections, not role nodes. Numbered forms such as `## 2. common_template`
with the name in backticks are accepted, as are numbered H3 `role` headings. Use
one unique section per name. Other backtick H2 names declare valid roles.

## 2. Annotated complete configuration

This self-contained example has no optional catalog dependency. The Mermaid
block defines routing; prose below the other headings is cooperative policy.

````markdown
# Example team

## 1. `edges`

```mermaid
graph LR
    manager --- builder
    manager --- reviewer
    builder --- reviewer
    class manager interface_node
    class reviewer command_approver_node
```

## 2. `common_template`

Read each POP Markdown file through EOF. Return evidence or a concrete blocker.
Keep the user's acceptance criteria attached to delegated work.

## 3. `manager`

### `role`

Coordinate this team and reconcile implementation and review evidence.

## 4. `builder`

### `role`

Implement scoped work and report checks and unresolved risks.

## 5. `reviewer`

### `role`

Review exact command requests and return the supplied approval or decline.

## 6. `message_footer`

Continue with `{reply_command} {reply_arguments}` after replacing the absolute body-file path.
Allowed contacts: {can_talk_to}.
````

Create consoles for the roles `manager`, `builder` and `reviewer` in
one canonical workspace directory below HOME. Role prose is cooperative policy.
Routes and exact command decisions are enforced by PanePals; runtime sandbox
permissions and human authorization remain separate. A review designation is
not permission to execute arbitrary prose or bypass the runtime.

The strict Mermaid subset accepts `graph`/`flowchart` directions, `---` edges,
simple labels/classes, `class` and `classDef`. It rejects other edge operators
and malformed or duplicate sections. Role names start alphanumeric, contain only
alphanumeric characters/hyphens, are at most 64 characters, and cannot be
`panepals` or `postman`. Both names are reserved. A class cannot invent an
unknown node. There is at most one designated reviewer and one local interface.
Legacy frontmatter `command_approver_node` is rejected; put that designation in
Mermaid. Explanatory README diagrams use broader Mermaid syntax and are not
copyable `edges` configurations.

For role descriptions, prefer `### role` with the name in backticks. Role-local
YAML scalar `role` remains a compatibility form. The full role body is
preserved; ordinary first-paragraph prose is not automatically a contact
summary.

## 3. Skill catalogs

```yaml
skill_path: ["~/.agents/skills", "~/.claude/skills", "~/.codex/skills"]
common_skills: [stay-lazy]
role_skills:
  builder: [development-workflow, git-github-operations]
skill_reload_interval: 15m
```

Custom configurations select their own defaults. Use configured role names.
See `help skills` for the reload rules and `help skill` for direct reads.

`skill_path` accepts these alternatives in the document's YAML frontmatter:

```yaml
skill_path: /absolute/installed/skills
```

```yaml
skill_path:
  - /absolute/first/skills
  - ~/other-skills
```

```yaml
skill_path:
  - path: /absolute/installed/skills
    skills: [panepals-records, panepals-send-message]
  - path: /absolute/another/skills
    skills: all
```

Each root contains Skill subdirectories with `SKILL.md` name/description
metadata. Relative paths resolve against the config directory, `~/` against
HOME. A catalog is sorted discovery metadata and source paths; it is not the
full Skill body, an installer, a tool grant or automatic execution. Install/read
Skills through the agent's ordinary mechanism. Missing roots are skipped; if
none exist, the external catalog is empty. Missing selected metadata in a
present root still fails archive rendering explicitly. Read-only topology/status
does not open catalogs. Legacy PING-only catalogs do not become ordinary-mail
catalogs, start timers or restore startup injection.

The practical repository example uses `../../skills` from its own directory.
When copying it to XDG, replace that root with the actual installed directory;
do not assume the repository remains at a private or fixed path.

### 3.1. Proposed pre-POP settings

The proposal below describes a future configuration contract for design review.
The parser at the protected baseline does not implement or apply `pre_pop`.

One optional ordered `pre_pop.sections` list controls selection and presentation
order for movable sections. An absent list uses all three defaults in this
order: `common-instructions`, `role-instructions`, `installed-skills`. An
explicit empty list places all movable sections in the message. For a nonempty
list, display only the selected movable sections in that order, one H2 at a
time. Place every unlisted movable section in the message and include it in the
stable per-ID shuffle. Reject unknown, duplicate and non-movable names before
using the configuration.

- `common-instructions`. Movable, pre-POP by default. Configured common prose,
  separate from the mandatory control contract.
- `role-instructions`. Movable, pre-POP by default. Prose for the verified
  recipient role.
- `installed-skills`. Movable, pre-POP by default. Display each resolved
  canonical name with the description from the selected package's SKILL.md.
  Apply the existing lookup precedence before deduplicating. This metadata
  is separate from required body loading.
- `contacts`. Fixed in mail with its existing shuffle key; it is invalid in
  `pre_pop.sections`.
- Frontmatter. Always first in mail. Version, identity, type and correlation,
  including body boundary.
- `body`. Always in mail. Literal sender message.
- `guidance`. Always in mail. Exact reply method or applicable typed action.
- `skills`. Always in mail. Required Skill names, including names not installed.

Contacts always stays in mail. The message has no separate ordering list. Rank
all eligible sections with the existing per-ID shuffle. Reuse `common` and
`role` for fallback. The installed catalog needs its own stable key distinct
from required `skills`. The pre-POP list cannot suppress caller binding,
authority, claim or typed correlation, required Skill loading, skips or blocked
read states. Required bodies still appear one at a time on the same claim. A
configured presentation change neither reclaims an existing message nor rewrites
a saved archive.

The related [recipient layout design](../docs/design/recipient-layout.md)
explains the archive and claim transitions.

Reject null and non-list values before creating a claim. Reuse
`skill_reload_interval` (15 minutes by default). At `0s`, display or load
required content whenever needed. A skipped or reused section does not extend
its last successful presentation time.

#### 3.1.1. Supplementary current configuration

````markdown
---
skill_path: ["~/.agents/skills"]
skill_reload_interval: 15m
common_skills: [stay-lazy]
role_skills:
  coordinator: [backlog-md, development-workflow]
---

# Example PanePals team

## 1. `edges`

```mermaid
graph LR
    coordinator --- builder
    class coordinator interface_node
```

## 2. `common_template`

Keep task notes with the assigned record and report unfinished work to the requester.

## 3. `coordinator`

Coordinate assigned work. Verify agreed evidence and return the outcome through the configured route.

## 4. `builder`

Implement assigned work and return the check results.
````

#### 3.1.2. Supplementary proposed configuration

````markdown
---
skill_path: ["~/.agents/skills"]
skill_reload_interval: 15m
common_skills: [stay-lazy]
role_skills:
  coordinator: [backlog-md, development-workflow]
pre_pop:
  sections: [installed-skills, common-instructions]
---

# Example PanePals team

## 1. `edges`

```mermaid
graph LR
    coordinator --- builder
    class coordinator interface_node
```

## 2. `common_template`

Keep task notes with the assigned record and report unfinished work to the requester.

## 3. `coordinator`

Coordinate assigned work. Verify agreed evidence and return the outcome through the configured route.

## 4. `builder`

Implement assigned work and return the check results.
````

The proposed sequence starts with an exact pre-POP reservation or resume.
It then completes the configured sections and required Skill bodies.
Final POP publishes the same verified archive path. See the linked design
for cursor and claim recovery behavior.

## 4. Recipient Markdown and footer substitutions

A message to builder starts with metadata and reading instructions. The
remaining sections vary in order by message ID. They include common policy,
the selected catalog, builder's role contract, contacts, reply instructions
and the literal sender body. Configured footer guidance stays with the reply
instructions. Read through EOF regardless of the sender body's position.

For example `{can_talk_to}` becomes builder's configured contacts. For a
request, `{reply_command} {reply_arguments}` becomes the config-aware command
and claimed request ID. For an ordinary reply, it instead shows
`--to <configured-role>` for a fresh request; the reply's ID is not a valid
target. These are single-brace substitutions, not shell expansion. Supported
placeholders are:

| Placeholder                               | Meaning                                                                                           |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------- |
| `{contacts_section}`, `{can_talk_to}`     | Recipient contact descriptions / comma-separated allowed addresses.                               |
| `{reply_command}`, `{reply_arguments}`    | Config-aware send command / exact request ID, or a fresh configured role after an ordinary reply. |
| `{message_id}`, `{input_request_id}`      | Current message / its input request ID, if any.                                                   |
| `{reply_to}`, `{fills_input_request_id}`  | Referenced original message / input-request IDs for replies.                                      |
| `{sender}`, `{recipient}`                 | Exact current addresses, including sessions for cross-session mail.                               |
| `{node}`, `{session_name}`, `{timestamp}` | Recipient role, recipient session and message creation time.                                      |
| `{reply_policy}`                          | Current reply obligation description.                                                             |
| `{required_reply_completion_gate}`        | Task-evidence reminder for reply-required mail.                                                   |

Typed execution/external requests use their fixed decision/report guidance
rather than a generic configured reply footer. An archived sent copy still
describes the intended recipient; it does not grant its reader that role.
Changing configuration later does not rewrite existing archives.

## 5. Direct parent/child interfaces

An interface pane can address the nearest live
interface in a parent or child canonical workspace directory on the same tmux
server. Each pane uses the `interface_node` role from its own registered
configuration; the roles may have different names. A live
interface at an intermediate directory blocks a shortcut; siblings, unrelated
roots, equal roots, and path-prefix lookalikes do not form routes. Native
session, role, pane, server, and workspace identity are checked before mail is
committed. The address remains `session:interface_node`, and exact replies use
the saved return address subject to the same current route check.

For example, give `parent` at `~/team` a `panepals.md` with
`interface_node: gateway` and give `alpha` at `~/team/alpha` a separate
`panepals.md` with `interface_node: messenger`. Start the live panes with those
roles and register each configuration by a normal configured operation
(such as `pop`); a preset launch registers its live panes after startup. The
parent addresses `alpha:messenger`, and alpha addresses `parent:gateway`.
Neither config needs a parent declaration or a `workspace_tree` override.

```text
~/team                 parent:gateway
├── alpha              alpha:messenger
│   └── deep           deep:gateway
├── beta               beta:gateway
└── alphaish           prefix:gateway
~/other                unrelated:gateway
```

With all shown interfaces live and registered, `parent`↔`alpha` and
`parent`↔`beta` are direct. `alpha`↔`deep` is direct; `parent`↔`deep` is
blocked by alpha's intermediate interface. `alpha`↔`beta` is a sibling route
and is blocked. `unrelated` has no containment route. `alphaish` shares only a
text prefix with `alpha`, so `alpha`↔`prefix` is blocked; it is a separate
direct child of `parent`. A missing registration, duplicate root, or ambiguous
interface binding fails closed. Session names select the native recipient;
canonical roots establish the relationship. For a complete same-role fixture,
see `testdata/config/hierarchy.md` in the repository.

## 6. External file entry and optional launching

The virtual external contact defaults to `owner`. To rename it, change both
occurrences in the edges block. Only the interface can contact this node.

```mermaid
graph LR
    owner --- coordinator
    class owner external_node
    class coordinator interface_node
```

See `panepals help external` for the fixed mailbox.

Optional YAML `presets` maps names to `columns`, each with ordered `panes`.
Agent panes require an existing unique `role` and exact shell `command`. A
title-only shell pane has a unique non-role `title`, no command, and no mail
recipient identity. At least one agent role is required. `launch-agents --list`
and `launch-agents <preset> --dry-run` are inert; only explicit launch starts
shells and commands in a new window of the verified invoking session, or a
dedicated session when `TMUX` is valid and `TMUX_PANE` is unset. New consoles
inherit the absolute config selection described above. No startup policy mail,
credentials, model flags or supervisor are added. Use installed
`help launch-agents` for selection, shell initialization, collisions and
partial-start cleanup.

## 7. Bounds and unsupported forms

Configuration is at most 1 MiB with lines at most 64 KiB, 256 roles and 1024
edges. Ordinary catalogs have at most 32 roots, 256 selected Skills per root,
256 combined Skills and 32 KiB generated metadata. Oversized content fails
explicitly; archive payloads also have the CLI's documented bounds. Presets have
at most 32 names, 8 columns and 64 panes, with 8192-byte UTF-8/NUL-free
commands. Unknown YAML is not an executable extension mechanism. Legacy TOML
overlays, other daemon policy keys, notifier registration and automatic PING are
not setup.

`launch-agents` sets the pane-local tmux option `@panepals_role` from each
agent's existing preset role. For a manual pane, run
`tmux set-option -p -t %3 @panepals_role builder` with its ID and role.
Without the option, the pane title supplies the role. The lowest numeric live
pane ID wins within one session and workspace for each role.

Receiving consoles must accept text/paste and `C-m`. Shell prompts and tmux
copy/input modes are not receiving consoles. Notification
failure leaves mail durable and never grants command approval. Consult installed
`help config`, `help send` and `help execute` for exact
commands.

## 8. Builtin standard configuration

An absent automatic XDG/HOME path selects the embedded complete standard team. A
custom file replaces it completely; there is no implicit role/catalog merge. Use
`panepals help config` for precedence, error handling and explicit
read-only inspection/export of the installed default.
Installed Skills are read with `panepals skill`;
`help skills` describes source and distribution ownership.

For send and execute, optional YAML frontmatter body_file_dirs replaces the
default allowed directories /tmp and the user's absolute TMPDIR. For example:

```yaml
body_file_dirs:
  - /Users/example/panepals-drafts
```

Both commands validate against the resolved directories. See [send](send.md)
for the input rules.
