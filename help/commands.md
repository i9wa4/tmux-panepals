# Commands

launch-agents <preset>: optional team creation from the current directory
and tmux context.

```sh
--list and --dry-run are inert; see help launch-agents.
```

channel-sync: bounded external inbox intake and report/decision catch-up.
sync-slack: relay addressed Slack messages and threaded reports; see help sync-slack.
sync-gh-issue <ISSUE_URL>: one bounded pass between a GitHub Issue's comments
and the external channel; see help sync-gh-issue.
channel-report-heredoc --to <external-POP'd-id> --state <done|blocked|pending>:

```sh
heredoc stdin; pending additionally requires --scope <action-context-SHA256>.
```

refresh-status: finite whole-server collection; busy skips immediately.
get-status: cached server JSON; no command-specific options or positional
arguments. get-status-oneline: read-only operator overview; no command-specific
arguments. pop: no command-specific options or positional arguments.
send-heredoc --to <node|session:node|POP'd-id[,POP'd-id...]>: heredoc stdin.
heartbeat --from remote --to coordinator: send one reminder from the verified
caller pane using a literal heredoc or the configured default. schedule-next
heartbeat --from remote --to coordinator: query the selected heartbeat
interval as JSON. daemon [--every <duration>] -- heartbeat --from remote --to
coordinator: optional foreground fresh-CLI loop. execute-heredoc --reason <why>:
heredoc stdin, child streams and final JSON on stderr. approve-execution --to
<one-POP'd-execution-request-id> --reason <why>. decline-execution --to
<one-POP'd-execution-request-id> --reason <why>. skill [<name> [reference]]:
browse embedded Skills or read an entry or reference; see help skill. resources:
materialize bundled offline helpers; see help resources.

Common: --config <absolute-panepals.md>, --help. Duplicate options fail.
Status commands accept --config for compatibility only; they never read it.
help [topic] and version are information-only. See help <command> for results.
