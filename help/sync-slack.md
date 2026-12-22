# sync-slack [--config <absolute-panepals.md>]

Run a foreground Socket Mode listener in an ordinary tmux pane in the
same session and workspace as one live interface (normally coordinator).
The embedded configuration needs no panepals.md, --from, --to or pane ID.

1. Use a dedicated Slack app and trusted private channel. Enable Socket Mode
   with an app token (connections:write), install the bot with groups:history
   and chat:write, subscribe to message.groups and invite it. Slack distributes
   events among open sockets. Another listener for the same app can take events.
2. In the listener shell only, load SLACK_APP_TOKEN (xapp-) and SLACK_BOT_TOKEN
   (xoxb-) from your secret manager. Set SLACK_CHANNEL_ID to the channel ID.

```sh
export SLACK_CHANNEL_ID=C0123456789
panepals daemon -- sync-slack
```

`panepals sync-slack` starts the same listener. Stop with Ctrl-C.
Use `panepals daemon --every 10s -- sync-slack` to change the five-second
history and outbox interval. Each pass logs delivered and posted counts and
history status. A separate notification line reports the tmux submission
attempt. It does not confirm that the agent processed the message.

## 1. Messages

All participants including other bots can request work and see responses.
No mention is required. Only new text messages and thread replies in this
channel with a post timestamp at or after startup are eligible. The parent
thread may be older. Keep the host clock synchronized. The listener ignores
its own posts, edits, empty text, unsupported subtypes and text over 32 KiB.
Attachments are ignored. Text cannot authorize execution.

Use `panepals pop` and read the archive. Reply with
`panepals send-heredoc --to <claimed-message-id>` to post in the original
thread. Start a top-level post with `panepals send-heredoc --to remote`.
If a GitHub Issue and Slack are both active, new sends to remote fail closed.
Use exact replies or separate sessions. Slack sends accept standard Markdown:

```sh
panepals send-heredoc --to remote <<'BODY'
## Test run

| Suite | Result |
| --- | --- |
| Routing | Passed |
BODY
```

Messages up to 12,000 characters use a Slack markdown block with a text
fallback. Longer messages and rejected blocks use plain text. Slack's 40,000
character message limit applies. Raw JSON is never interpreted as Block Kit.

## 2. Recovery

Under XDG_STATE_HOME (default ~/.local/state), GitHub uses
`panepals-github-sync/<key>/` and Slack uses
`panepals-slack-sync/<key>/<team>-<channel>/`. Both derive the key from the
workspace, session name and interface role. The Slack listener holds one
process lock per interface. The directory contains inbox, read and outbox.
Only the listener needs Slack credentials. Stopping it disables new Slack
sends to remote. Replies stay with the original destination.

After startup, the listener retries disconnects and intake failures every
five seconds, rechecking the same workspace, session identity and interface.
A replacement pane for that role can resume delivery. Startup configuration,
authentication and duplicate-listener errors require operator action.

Socket Mode delivers live events. The listener also polls
`conversations.history` for channel posts since startup, even if the socket
disconnects. Both paths use the same mailbox filenames. History does not
recover thread-only replies. Restarting starts a new time window and keeps
local mail. A crash after Slack accepts a post but before the local receipt
is saved can duplicate a reply.
