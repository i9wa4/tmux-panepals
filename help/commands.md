# Commands

launch-agents <preset>: optional team creation from the current directory
and tmux context.

```sh
--list and --dry-run are inert; see help launch-agents.
```

Use `save-roles FILE` and `restore-roles FILE` with tmux-resurrect hooks.
See `panepals help save-roles` for setup.

get-status [--refresh] [--oneline | --graph] reads JSON, a compact line or
Mermaid. Refresh alone reports collection JSON. pop claims one message. Use send
--to
<node|session:node|claimed-id> --body-file <absolute path>.

`adapter slack` runs the session Slack connection. `external` accepts local
stdin. See `panepals help external`.

execute --reason <why> requires --body-file <absolute path>. Use approve or
decline with --to `<claimed-execution-id>` and --reason <why> for execution
decisions. skill [<name> [reference]] reads an installed Skill or reference.

Common: --help. Duplicate options fail.
help [topic] and version are information-only. See help <command> for results.
