# Commands

launch-agents <preset>: optional team creation from the current directory
and tmux context.

```sh
--list and --dry-run are inert; see help launch-agents.
```

get-status [--oneline | --refresh] reads the cached JSON, shows a compact line
or collects a new snapshot. pop claims one message. Use send-heredoc --to
<node|session:node|claimed-id> with heredoc stdin.

heartbeat --from owner --to coordinator sends one reminder. daemon runs a
recurring heartbeat or serves an external adapter. See help daemon.

execute-heredoc --reason <why> takes heredoc stdin. Use approve or decline
with --to `<claimed-execution-id>` and --reason <why> for execution decisions.
skill [<name> [reference]] reads an embedded Skill or reference.

Common: --config <absolute-panepals.md>, --help. Duplicate options fail.
Status commands accept --config for compatibility only; they never read it.
help [topic] and version are information-only. See help <command> for results.
