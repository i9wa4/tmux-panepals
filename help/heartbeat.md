# heartbeat [--config <absolute-panepals.md>] --from heartbeat --to INTERFACE_ROLE

Send one reminder as the logical `heartbeat` sender from a verified ordinary
role pane in the interface's tmux session and canonical workspace.

```sh
panepals heartbeat --from heartbeat --to coordinator
```

The selected configuration must permit `heartbeat` to send to the named
`interface_node`. Both flags require nonempty values; `--from` must be
`heartbeat`. The verified physical caller remains bound to its native pane and
workspace. A pane titled `heartbeat` is not required, and zero or multiple such
panes do not change this route.

A quoted heredoc supplies a manual body. With empty stdin, the CLI reads
`daemon.defaults.heartbeat.body` from the selected configuration. The archive
records `From: heartbeat` and has no reply obligation. Read it using
`panepals pop`. Record progress in Backlog.md and use ordinary mail to raise a
decision through the configured route.

To schedule the same operation with the embedded 30-minute interval, run from
the verified ordinary role pane:

```sh
panepals daemon -- heartbeat --from heartbeat --to coordinator
```
