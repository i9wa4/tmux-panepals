# Slack adapter

Run `panepals adapter slack` in a separate pane of the interface session.
Use a private channel with trusted participants. The adapter receives
text posts and replies in the configured channel without a mention.
Verify the sender before acting on a message.

## 1. Set up Slack

[Create an app](https://api.slack.com/apps) from this manifest. Install
it and invite the bot to the configured channel.

```yaml
display_information:
  name: PanePals
features:
  bot_user:
    display_name: PanePals
oauth_config:
  scopes:
    bot:
      - groups:history
      - chat:write
settings:
  event_subscriptions:
    bot_events:
      - message.groups
  socket_mode_enabled: true
```

## 2. Configure the adapter

The adapter reads these environment variables. Keep tokens out of Git.

- `SLACK_APP_TOKEN` from Basic Information with `connections:write`
- `SLACK_BOT_TOKEN` from OAuth & Permissions
- `SLACK_CHANNEL_ID` from the channel link

Use a separate app per concurrent session. Slack distributes events across
[open connections](https://docs.slack.dev/apis/events-api/using-socket-mode/).
Invite the bot only to this channel. Slack grants history access to
every private channel the bot joins. PanePals filters by workspace and
channel ID. History recovers unedited top-level posts only. Replies
require a live connection. The adapter skips its own posts, edits,
deletions, empty text and messages over 32 KiB.

## 3. Reduce permissions on an existing installation

Drain pending mail, stop the adapter and remove the old user token from
its environment. Revoke previous grants, uninstall the old installation
and install with the manifest above. Verify the granted bot scopes and
absence of user scopes. Update the bot token and invite the bot again.
Keep the same workspace, channel and session to preserve local delivery
records.

See [adapter design](design/slack-adapter.md) for delivery and recovery.
