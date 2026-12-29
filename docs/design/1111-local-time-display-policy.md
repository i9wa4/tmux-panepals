# Issue #1111: local time in human displays

[Messaging Help](../../help/messaging.md#2-time-values) owns the user-facing
display boundary. Canonical UTC instants remain the keys for identity,
ordering and persistence. A local presentation belongs to the same
validated instant, with an explicit numeric offset.

The shared Go formatter accepts a validated instant and a location selected
at the presentation boundary. Invalid stored text remains unknown or an
error. The formatter never changes the original ID, path, claim, log
directory or saved snapshot. A generic notification does not identify the
message the next POP will claim.

Verification uses injected locations and fixed UTC instants. Cover both
offsets in a repeated hour, daylight-saving gaps, rollover, fractional
seconds and UTC. Check that two display fields representing the same
operation use one instant and that legacy IDs use verified creation
metadata. Compare exact stored artifacts, unchanged JSON fields and
saved-status bytes. An empty POP has no message display timestamp.

[Issue #1111](https://github.com/i9wa4/tmux-panepals/issues/1111)
and
[complete surface and fixture inventory](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/docs/design/1111-local-time-display-policy.md).
