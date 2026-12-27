# panepals — daemonless mail for tmux agents

```sh
get-status            Read the saved whole-server JSON snapshot
get-status --oneline  Read a compact human overview of the selected tmux server
get-status --refresh  Collect a new snapshot
launch-agents         Launch a configured team
save-roles FILE       Append local roles to a fresh tmux-resurrect snapshot
restore-roles FILE    Restore roles before pane processes start
pop                   Claim one own unread message; return its archive path
send-heredoc          Send a new request or reply to claimed message IDs
external              Exchange one batch with the external mailbox
execute-heredoc       Run source in an initialized shell after needed approval
approve               Approve one own POP'd execution request, with a reason
decline               Decline one own POP'd execution request, with a reason
help [topic [ref]]    Read embedded Markdown commands and workflows
skill [<name> [ref]]  Browse installed Skills or read an entry/reference
version               Print build version JSON
```

Each workspace command accepts one absolute --config override. Default:
$XDG_CONFIG_HOME/panepals/panepals.md, or $HOME/.config/panepals/panepals.md.
If that automatic path is absent, the embedded standard team is used. Custom
configuration is a complete override. Read help config and skill
panepals-send-message for setup and first contact. No daemon startup is needed.
Send and execute accept quoted heredoc stdin. POP takes no message ID. Generic
tmux paste and bounded, spaced C-m retries notify existing agent consoles. No
model API, registration or provider-specific parser is used. Notification
uncertainty never reverses durable mail. Read the complete POP archive before
acting.

Use help <command> or <command> --help for details. Help/version need no tmux.

Bare panepals prints usage.
