# Product direction

The usual setup is one tmux session per directory level. For example,
`~/ghq/github.com` delegates to `~/ghq/github.com/i9wa4`, which delegates
to `~/ghq/github.com/i9wa4/dotfiles`. Each parent sends work through the
immediate child's verified interface and checks the returned evidence.
See the [Backlog review loop](../../skills/backlog-md/references/review-loop.md)
for ownership and acceptance.

PanePals coordinates agents using readable durable mail and short foreground
commands. A sender owns publication and a bounded notification attempt; the
recipient owns POP, full reading and response. No permanent PanePals process,
daemon startup, RPC, retry queue or implicit task scheduler is required.

The [architecture](file-first-architecture.md) owns storage/identity contracts.
[Notification](notification.md) owns recipient activation, and
[command approvals](../../help/execution.md) owns the bounded approval wrapper.
Keep one canonical contract rather than parallel operational workflows.

[Agent Runtime Feature Differences](agent-runtime-feature-differences.md)
records which behavior belongs to PanePals and which behavior belongs
to Claude Code or Codex CLI. Future observers are a separate decision.
