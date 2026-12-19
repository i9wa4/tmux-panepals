# daemon [--config <absolute-panepals.md>] [--every <duration>] -- heartbeat --to INTERFACE_ROLE | github-sync ISSUE_URL

Opt-in foreground scheduler for one command, either
`heartbeat --to <interface-role>` or `github-sync ISSUE_URL`. Start it in a tmux
pane. Startup loads the selected configuration to verify the caller. An eligible
role pane remains the caller. From an ordinary pane, the daemon looks for
exactly one live eligible role pane in the same session and workspace.
`github-sync` runs as the interface role and delivers Issue comments there.
`heartbeat` runs from the dedicated `heartbeat` pane and delivers a reminder to
the verified interface named by `--to`. The `startup caller` line names the role
running the command. If an ordinary pane has zero or multiple candidates,
startup fails before scheduling. When several roles are eligible, start the
daemon from the role pane you intend to use. The child still applies its usual
routing and external channel checks. With the embedded configuration,
`github-sync` derives its private mailbox from the verified interface; see
`panepals help github-sync`.

The daemon asks the currently resolved `panepals` CLI for the next due time
(`schedule-next`, given the same command and arguments), sleeps, then runs a
fresh CLI subprocess with the same arguments and waits for it to exit. The
Issue URL comes only from the invocation and is passed through
unchanged; the daemon does not read or validate it. The child reads the current
selected defaults: the heartbeat body, and the interval for either command
(`daemon.defaults.<command>.every`; the embedded default is 30m for heartbeat
and 5s for `github-sync`). `--every` replaces the schedule query's interval.
The daemon inherits the child's stdout and stderr directly and stops on a
child or scheduling error. Stop it with an interrupt.
Configured and explicit intervals must be at least one second. An elapsed
schedule response is rebased by one interval to avoid a busy loop. A future
due time closer than one second is clamped to one second after the query. The
schedule query response is limited to 4096 bytes.

Each query and run resolves the executable on `PATH` again. An immutable
binary path or a PATH entry that does not change will keep selecting the
old CLI. The daemon does not keep mail state.
