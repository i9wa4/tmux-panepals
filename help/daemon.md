# daemon

```sh
panepals daemon [--every 30m] -- heartbeat --from owner --to coordinator
panepals daemon -- external DESTINATION
```

Start a heartbeat in an ordinary tmux pane in the target session. The daemon
verifies the pane, runs the current CLI once per interval and waits for its
exit. It reads `daemon.defaults.heartbeat.every` from the selected configuration
unless `--every` overrides it. The minimum interval is one second. The child
checks the route and reads the current default body. A failed child stops the
loop. Use the configured external name in place of `owner` if renamed.

An external adapter owns the second form and communicates over stdin/stdout.
It does not take `--every`. See `panepals help external-filesystem-channel`.
