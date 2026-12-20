# heartbeat [--config <absolute-panepals.md>] --from SOURCE --to RECIPIENT

Send one local reminder from a verified physical pane in the same tmux session
and canonical workspace as the configured route. The pane may have any title.

```sh
panepals heartbeat --from remote --to coordinator
panepals heartbeat --from builder --to coordinator
```

Both flags are required. The selected configuration must contain the directed
`SOURCE` to `RECIPIENT` edge, or the reserved `remote` to configured interface
route. `--from heartbeat` is forbidden. The physical caller is verified by
pane, session and workspace. Its title does not determine the sender.

A quoted heredoc supplies a manual body. With empty stdin, the CLI reads
`daemon.defaults.heartbeat.body` from the selected configuration. The archive
records the configured `From` value and has no reply obligation. Read it using
`panepals pop`. Record progress in Backlog.md and use ordinary mail to raise a
decision through the configured route.

To schedule the same operation with the embedded 30-minute interval, run from
the verified physical pane:

```sh
panepals daemon -- heartbeat --from remote --to coordinator
```
