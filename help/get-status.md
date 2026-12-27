# get-status — return the saved server snapshot verbatim

```sh
panepals get-status [--oneline | --refresh] [--config <ignored-path>]
```

TMUX selects the explicit socket,PID,index; no agent caller is inferred and
TMUX_PANE is unnecessary. The PID, when nonzero, must match the saved PID.
--config is accepted but never opened and never changes the server's membership.

Returns exactly the saved status.json bytes, including its original as_of.
version/server/started_at/as_of/coverage/sessions describe one collection.
sessions[].id/name/windows[].id/index/name/layout/panes[] retain native
identity. Each pane carries id/pid/title/workspace, geometry, dead/linked,
capture, status and scope. Ordinary/unregistered panes have null status/scope. A
status row uses node, unread_count, inbound_count, outbound_count, draft_count,
failed_count, last_pop_at, last_capture_at, last_screen_change_at and optional
reason. Unknown counts are null, never fabricated zeroes. Scope records
attributed configuration, outgoing edges and interface role.

This is an operator-wide observation, not authority to manage/send/read any
visible mailbox. Select your assigned server/session/native pane/workspace
before using a row. Parent/child interface relations require current native
bindings, each peer's registered scope and canonical directory containment;
the cached row alone cannot authorize a route.

No native tmux query, discovery, mail scan, initialization, lock, recovery,
refresh, persistent invocation log or pruning occurs. Missing/malformed or
incompatible snapshots return status=unavailable plus reason, stderr and
nonzero. A valid old snapshot stays old. Reading it does not verify live
incarnation. Run get-status --refresh explicitly when collection is needed; do
not poll empty POP. See `panepals help cli-spec` and `help server-status` for
the exact contract.

## 1. `--oneline`

```sh
panepals get-status --oneline [--config <absolute-path>]
```

TMUX selects the native
server; TMUX_PANE is not needed. Both getters read the same saved snapshot.
For a tmux #() job, pass its actual socket explicitly, for example:

```sh
TMUX=/absolute/socket,PID,0 panepals get-status --refresh
TMUX=/absolute/socket,PID,0 panepals get-status --oneline
```

External tmux status integration should refresh then render even when refresh is
busy or fails; quote actual native socket/PID and preserve stderr diagnostics.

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
--config is accepted but never read. No tmux, discovery, mail scan, state
writes, locks, invocation logs or hidden refresh occurs. Reading cannot verify a
current server incarnation. See the refresh section below.

Emoji are emitted intact, including the red heart's variation selector.
Display width depends on tmux/terminal/font; no byte/column truncation is done.

## 2. `--refresh`

Collect one finite snapshot of the explicitly selected TMUX server, across all
sessions/windows/panes. TMUX must contain socket,PID,index; PID 0 means unknown.
No caller role or TMUX_PANE is required. --config is accepted for compatibility
but never read or used to choose membership. Configuration attribution comes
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
