# get-status — inspect the server snapshot

```sh
panepals get-status [--refresh] [--oneline | --graph]
```

TMUX selects the explicit socket,PID,index; no agent caller is inferred and
TMUX_PANE is unnecessary. The PID, when nonzero, must match the saved PID.

Without flags, returns exactly the saved status.json bytes, including its
original as_of. version/server/started_at/as_of/coverage/sessions describe one
collection. sessions[].id/name/windows[].id/index/name/layout/panes[] retain
native identity. Each pane carries id/pid/title/workspace, geometry,
dead/linked, capture, status and scope. Ordinary/unregistered panes have null
status/scope. A status row uses node, unread_count, inbound_count,
outbound_count, draft_count, failed_count, last_pop_at, last_capture_at,
last_screen_change_at and optional reason. Unknown counts are null, never
fabricated zeroes. Scope records attributed configuration, outgoing edges and
interface role.

The saved JSON is the single input to both views. Rendering uses the clock
only for age. Each pane includes `current_command` and can include `pending`
groups sorted by oldest message first. For example:

```json
{
  "current_command": "codex",
  "pending": [
    {"kind":"outbound","role":"builder","count":2,"oldest_at":"2026-12-30T01:02:00Z"}
  ]
}
```

This pane awaits two answers from its local builder. See
`panepals help server-status` for group semantics.

This is an operator-wide observation, not authority to manage/send/read any
visible mailbox. Select your assigned server/session/native pane/workspace
before using a row. Parent/child interface relations require current native
bindings, each peer's registered scope and canonical directory containment;
the cached row alone cannot authorize a route.

Without --refresh, no native tmux query, discovery, mail scan, initialization,
lock, recovery, refresh, persistent invocation log or pruning occurs.
Missing/malformed or incompatible snapshots return status=unavailable plus
reason, stderr and nonzero. A valid old snapshot stays old. Reading it does not
verify live incarnation. Run get-status --refresh explicitly when collection is
needed; do not poll empty POP. See `panepals help cli-spec` and
`help server-status` for the exact contract.

## 1. `--oneline`

```sh
panepals get-status --oneline
```

TMUX selects the native
server; TMUX_PANE is not needed. Both getters read the same saved snapshot.
For a tmux status job, use the server environment supplied by tmux.

```sh
panepals get-status --refresh --oneline
```

Output is one line: [0]🟩💛:🟢 [1]⬛🟥
[N] is native session $N, sorted numerically. ':' separates included windows
in window-index order. Panes use physical top/left order within each window.

Shape: square = unread or inbound reply work (wins over outbound waits);
heart = only outbound reply waits; circle = all three counts zero.
Unknown/invalid required counts produce '?'. Draft/failed counts do not alter
this palette. A circle is not task completion or proof of a healthy process.

Color by age of last observed screen change, when capture is fresh:

```sh
<1 minute       🟢 🟩 💚
1–<5 minutes    🟡 🟨 💛
5–<15 minutes   🟠 🟧 🧡
>=15 minutes    🔴 🟥 ❤️
unknown         ⚫ ⬛ 🖤
```

Capture freshness is independently fixed at less than 2 minutes. A capture
exactly 120 seconds old, missing baseline/comparison, invalid/future times or
replaced native pane makes activity unknown. Red means old observed screen
movement, not failure or a stopped agent. Equal samples do not prove continuous
inactivity. Screen movement can be a spinner or pasted input.

Rows with saved agent status produce glyphs. Unbound, dead, linked, renamed or
ambiguous role panes have unknown counts. Ordinary panes add no glyph; every
saved native session still displays its [N], including sessions without agents.
Missing/malformed/incompatible cache emits '?' and exits nonzero, with stderr.
Partial coverage and per-node uncertainty have stderr diagnostics. Valid stale
snapshots remain dated; current time only ages glyph color, never changes as_of.
No tmux, discovery, mail scan, state
writes, locks, invocation logs or hidden refresh occurs. Reading cannot verify a
current server incarnation. See the refresh section below.

Emoji are emitted intact, including the red heart's variation selector.
Display width depends on tmux/terminal/font; no byte/column truncation is done.

## 2. `--refresh`

Collect one finite snapshot of the explicitly selected TMUX server, across all
sessions/windows/panes. TMUX must contain socket,PID,index; PID 0 means unknown.
No caller role or TMUX_PANE is required. Configuration attribution comes
from provenance saved by verified normal operations in each workspace.

One nonblocking OS advisory lock protects refresh; busy returns skipped_busy
immediately with exit 0. Owner metadata is best effort. Long-held contention is
reported with PID/invocation/phase/age; never delete, steal or force-unlock it.
Refresh has a two-second total budget, a one-second capture sweep (64 panes,
200ms per native frame), and a 30-second cadence for each matching live process.
Partial coverage retains actual per-pane times; uncaptured panes remain due.
Unknown node summaries are counted separately from unavailable captures.

Atomic status.json is under the private state-root %status/socket-hash
namespace. Refresh saves a fingerprint and timestamps for each capture. It
leaves existing screen history untouched. The prior snapshot survives failures
before publication. A post-rename sync failure reports uncertain durability.
Output: updated, skipped_busy, partial or error. Partial/error exits nonzero
and explains failure on stderr. Mail success and notification safety do not
depend on this supplemental observation.

When a snapshot has `as_of`, CLI JSON also includes `display_as_of`: the same
instant in the machine-local timezone with a numeric offset. Saved status and
`get-status` keep the canonical UTC `as_of` without this display field.

## 3. Graph and combined output

```sh
panepals get-status --graph
panepals get-status --refresh --graph
```

Choose at most one of `--graph` and `--oneline`. Either can precede or
follow `--refresh`. Invalid combinations fail before refreshing. A standalone
`--refresh` still emits its JSON collection result. With a format, only that
format goes to stdout. A busy collector leaves the current snapshot in use.
A partial or failed refresh reports on stderr and exits nonzero even when
the latest saved view can still be printed. A successful read (including
old or partial data) exits zero. Without usable data, graph output is empty,
oneline prints `?`, and both exit nonzero. Refresh a pre-graph cache before
requesting Mermaid.

The graph is bare Mermaid. Each subgraph groups live panes with an explicit
`@panepals_role` by session. Absent roles and external endpoints stay in
JSON. A comment records the saved UTC observation time and coverage.

Each label uses the oneline mail glyph, pane ID, role and time since the
last observed screen change. Durations use seconds below a minute, minutes
below an hour and hours with optional minutes thereafter (even `30h40m`).
A stale capture or unknown change time gives `?`. Screen changes do not
prove task progress. Solid lines represent verified bindings. Arrows run
from parent to child. Dotted links have reasons in JSON. A line describes
a route, not the destination of an outstanding message.

Example with six active roles from the built-in configuration:

```mermaid
graph LR
    %% as_of 2026-12-30T00:00:00Z / coverage complete
    subgraph s11 ["$11 home"]
        p68["🟢 %68 coordinator 35s"]
        class p68 interface_node
        p69["🟥 %69 builder 32m"]
        p70["❤️ %70 builder-alt 2h15m"]
        p67["🟡 %67 approver 2m"]
        class p67 command_approver_node
        p71["🟠 %71 review-lead 8m"]
        p72["🔴 %72 review-peer 30h40m"]
    end
    p67 --- p68
    p67 --- p69
    p67 --- p70
    p67 --- p72
    p69 --- p68
    p70 --- p68
    p68 --- p71
    p71 --- p72
```
