# Slack adapter

Run `panepals adapter slack` in a separate pane of the interface session.
Use a private channel shared only with the bot. Personal notifications can
include summaries of private conversations.

## 1. Set up Slack

[Create an app](https://api.slack.com/apps) from the manifest below or
update an existing app. Install it and invite the bot to the channel.
For channel delivery alone, omit `user` and `user_events`.

```yaml
display_information:
  name: PanePals
features:
  bot_user:
    display_name: PanePals
oauth_config:
  scopes:
    bot:
    - channels:history
    - groups:history
    - chat:write
    user:
    - channels:history
    - groups:history
    - im:history
    - mpim:history
    - usergroups:read
settings:
  event_subscriptions:
    bot_events:
    - message.channels
    - message.groups
    user_events:
    - message.channels
    - message.groups
    - message.im
    - message.mpim
  socket_mode_enabled: true
```

## 2. Configure the adapter

The adapter reads these environment variables. Keep tokens out of Git.

- `SLACK_APP_TOKEN` from Basic Information with `connections:write`
- `SLACK_BOT_TOKEN` from OAuth & Permissions
- `SLACK_CHANNEL_ID` from the channel link
- Optional `SLACK_USER_TOKEN` from OAuth & Permissions for personal alerts

Use a separate app per concurrent session. Slack distributes events across
[open connections](https://docs.slack.dev/apis/events-api/using-socket-mode/).
History recovers top-level posts only. Thread replies and personal alerts
require a live connection. Check uncertain deliveries before retrying.

## 3. Migrate an existing queue

Drain pending mail and stop the old listener and sync worker. Before the
first start, move the previous worker's `TEAM-CHANNEL` queue directory,
including hidden checkpoints, into the original session's
`$XDG_STATE_HOME/panepals/external/queue/`. The default state directory is
`~/.local/state`. Never overwrite or merge queues.

See [adapter design](design/slack-adapter.md) for delivery and recovery.
