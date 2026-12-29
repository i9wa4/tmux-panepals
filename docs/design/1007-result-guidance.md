# Result guidance

[Messaging Help](../../help/messaging.md#1-result-guidance) describes how
to use the optional instruction field. The CLI derives it from the same
bounded caller summary as the reported counts. Keeping advice next to the
result avoids requiring agents to recall standing instructions at the point
of action.

The pure
[result guidance function](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/internal/cli/result_guidance.go)
preserves existing result text and composes only applicable hints. Unknown
counts provide no evidence. The operation result, its failure or recovery
fields, and the exact archive remain authoritative. Guidance performs no work
and a count does not identify an individual request.

[Issue #1007](https://github.com/i9wa4/tmux-panepals/issues/1007) preserves
the open real-agent effectiveness question. Tests establish output and
negative cases, including a failed or empty POP and unknown counts. They
do not measure whether real agents follow the advice. Notification-time
guidance remains a separate behavior and should agree on reply semantics.
[Original PR](https://github.com/i9wa4/tmux-panepals/pull/1132),
[reply tray design evidence](https://github.com/i9wa4/tmux-panepals/pull/1207)
and
[retained verification and historical tray assumptions](https://github.com/i9wa4/tmux-panepals/blob/3e64b40e9b6d2d4f0b426fe1615de220f7c5bb98/docs/design/1007-result-guidance.md).
