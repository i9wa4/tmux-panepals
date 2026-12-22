# daemon [--config <absolute-panepals.md>] [--every <duration>] -- heartbeat --from SOURCE --to RECIPIENT | sync-gh-issue ISSUE_URL | sync-slack

For Slack, `panepals daemon -- sync-slack` runs the continuous listener
directly. See `panepals help sync-slack`. The scheduling rules below apply to
heartbeat and GitHub only.

Opt-in foreground scheduler for one command, either
`heartbeat --from <source> --to <recipient>` or `sync-gh-issue ISSUE_URL`. Start
it in a tmux pane. Startup loads the selected configuration and verifies the
physical caller's native server, session, pane and canonical workspace.
Heartbeat accepts an ordinary caller and requires one live recipient role pane.
It records the configured logical sender. The heartbeat startup line names the
physical caller pane. GitHub sync retains its interface-role selection: from an
ordinary pane it requires exactly one live eligible interface pane in the same
session and workspace. Its startup line names that role and pane. Each child
rechecks identity and route. With the embedded configuration, `sync-gh-issue`
derives its private mailbox from the verified interface; see
`panepals help sync-gh-issue`.

The daemon asks the currently resolved `panepals` CLI for the next due time
(`schedule-next`, given the same command and arguments), sleeps, then runs a
fresh CLI subprocess with the same arguments and waits for it to exit. The
Issue URL comes only from the invocation and is passed through
unchanged; the daemon does not read or validate it. The child reads the current
selected defaults: the heartbeat body, and the interval for either command
(`daemon.defaults.<command>.every`; the embedded default is 30m for heartbeat
and 5s for `sync-gh-issue`). `--every` replaces the schedule query's interval.
The daemon inherits the child's stdout and stderr directly and stops on a
child or scheduling error. Stop it with an interrupt.
The GitHub child defers lock contention to the next scheduled pass and logs
the reason. This does not confirm delivery or repeat an uncertain POST.
Configured and explicit intervals must be at least one second. An elapsed
schedule response is rebased by one interval to avoid a busy loop. A future
due time closer than one second is clamped to one second after the query. The
schedule query response is limited to 4096 bytes.

Each query and run resolves the executable on `PATH` again. An immutable
binary path or a PATH entry that does not change will keep selecting the
old CLI. The daemon does not keep mail state.
