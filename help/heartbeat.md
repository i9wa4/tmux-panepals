# heartbeat [--config <absolute-panepals.md>] --to INTERFACE_ROLE

Send one Backlog reminder as `heartbeat`. In the interface's tmux session
and workspace, create a dedicated pane and title it `heartbeat`. For example,
run these commands in the pane you have set aside for heartbeat.

```sh
tmux select-pane -T heartbeat
panepals heartbeat --to coordinator
```

The selected configuration must permit `heartbeat` to send to the named
`interface_node`. The embedded configuration uses `coordinator`. Both
the verified heartbeat pane and the explicit `--to` are required.

A quoted heredoc supplies a manual body. With empty stdin, the CLI reads
`daemon.defaults.heartbeat.body` from the selected configuration. The
archive records `From: heartbeat` and has no reply obligation. Read it
using `panepals pop`. Record progress in Backlog.md and use ordinary mail
to raise a decision through the configured route.

To schedule the same operation every 30 minutes with the embedded
configuration, run:

```sh
panepals daemon -- heartbeat --to coordinator
```
