# sync-slack [--config <absolute-panepals.md>]

Run one foreground Socket Mode connection for a dedicated private channel.
Use a dedicated Slack app. Slack distributes events across its open sockets,
so sharing the app with another listener can lose messages.

1. Configure one interface using `panepals help external-filesystem-channel`.
   Use a separate mailbox root for this team and channel.
2. Enable Socket Mode with an app token (`connections:write`). Install the
   bot with `groups:history` and `chat:write`, subscribe to `message.groups`
   and invite it to the private channel. Every member who can post there
   can request work and read reports. Only invite trusted participants.
3. In a separate shell, load SLACK_APP_TOKEN (xapp-) and SLACK_BOT_TOKEN
   (xoxb-) from your secret manager. Keep them out of the agent's environment.
   Set SLACK_CHANNEL_ID to the channel ID, not the channel name. Supply the
   native target socket and interface pane from the same tmux server:

```sh
export SLACK_CHANNEL_ID=C0123456789
TMUX_PANE=%7 panepals sync-slack --config /absolute/panepals.md
```

Replace %7 with the interface pane ID. Leave that pane running the agent.
Stop the listener with Ctrl-C. A channel post or thread reply must start
with a real mention, for example `@playground-mawatari check the test result`.
Plain text and bot messages are eligible. Edits, self posts, unaddressed
messages and requests exceeding the 32 KiB intake limit are ignored.
Send text only. The bridge does not fetch attachments or thread history.

The agent uses normal pop and channel-report-heredoc. Each addressed message
is a separate request. Reports go to the original thread. Slack replies
cannot approve pending decisions. The bridge checks for outbox changes every
five seconds and records sent report IDs under the mailbox root. A crash
between Slack accepting a post and recording its receipt can duplicate it.
Reconnects recover local mail and reports, without backfilling missed Slack
events. Re-send a missed request after checking the thread and local mail.
