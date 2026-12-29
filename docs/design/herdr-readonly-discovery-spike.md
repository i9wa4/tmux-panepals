# Historical Herdr read-only discovery

The discovery spike separated read-only projection from backend mutation.
Native response identity, bounded schema verification and unavailable
states were essential to deciding whether a backend could supply reliable
status. This was an investigation of Herdr. The
[file-first architecture](file-first-architecture.md) and
[CLI specification](../../help/cli-spec.md) describe current behavior.

[Complete retained discovery design](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/docs/design/herdr-readonly-discovery-spike.md)
includes activation assumptions, protocol and schema checks, identity
mapping, and the status projection.
