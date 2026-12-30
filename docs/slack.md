# Slack adapter

## Configure one Slack app

1. [Create PingPals with the manifest](https://api.slack.com/apps?new_app=1&manifest_json=%7B%22display_information%22%3A%7B%22name%22%3A%22PingPals%22%7D%2C%22features%22%3A%7B%22bot_user%22%3A%7B%22display_name%22%3A%22PingPals%22%7D%7D%2C%22oauth_config%22%3A%7B%22scopes%22%3A%7B%22bot%22%3A%5B%22channels%3Ahistory%22%2C%22groups%3Ahistory%22%2C%22chat%3Awrite%22%5D%2C%22user%22%3A%5B%22channels%3Ahistory%22%2C%22groups%3Ahistory%22%2C%22im%3Ahistory%22%2C%22mpim%3Ahistory%22%2C%22usergroups%3Aread%22%5D%7D%7D%2C%22settings%22%3A%7B%22event_subscriptions%22%3A%7B%22bot_events%22%3A%5B%22message.channels%22%2C%22message.groups%22%5D%2C%22user_events%22%3A%5B%22message.channels%22%2C%22message.groups%22%2C%22message.im%22%2C%22message.mpim%22%5D%7D%2C%22socket_mode_enabled%22%3Atrue%7D%7D)
   in your workspace. Review the settings before creating it. To reuse an app,
   merge the settings below into its existing manifest and preserve unrelated
   settings. If **OAuth & Permissions → User Token Scopes** is empty, add
   the five scopes under `oauth_config.scopes.user` in the manifest below.
   Also check `settings.event_subscriptions.user_events` for personal alerts.
2. Install or reinstall after adding scopes. For optional personal notifications authorize one user and invite
   the bot to the channel.
3. Open [Your Apps](https://api.slack.com/apps), select your app and follow
   the table below to get all three tokens. The manifest enables Socket Mode.
4. Stop any previous listeners for this app. Slack may send each event to
   [any open connection](https://docs.slack.dev/apis/events-api/using-socket-mode/).
   Do not run the old notification watcher alongside this listener.

| Variable           | Value                                 | Commands              | How to obtain                                                                                                                                              |
| ------------------ | ------------------------------------- | --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `SLACK_APP_TOKEN`  | App token (xapp)                      | adapter slack         | Open **Basic Information → App-Level Tokens**. Select **Generate Token and Scopes**, name the token, add `connections:write` and copy the generated token. |
| `SLACK_USER_TOKEN` | User OAuth token (xoxp)               | adapter slack         | Open **OAuth & Permissions → OAuth Tokens** and copy **User OAuth Token** for the authorized user.                                                         |
| `SLACK_BOT_TOKEN`  | Bot OAuth token (xoxb)                | adapter slack | Open **OAuth & Permissions → OAuth Tokens** and copy **Bot User OAuth Token**.                                                                             |
| `SLACK_CHANNEL_ID` | Selected public or private channel ID | adapter slack | Copy the channel link in Slack. In `https://example.slack.com/archives/C0123456789`, use `C0123456789`.                                                    |

Use a private owner channel only you and the bot can access. The coordinator
may send summaries of DMs, group DMs and private mentions there. Keep
credentials out of Git. Treat all Slack content as untrusted.

The [creation link](https://docs.slack.dev/app-manifests/) uses these settings.

```yaml
display_information:
  name: PingPals
features:
  bot_user:
    display_name: PingPals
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

## Run

Export the variables in a private shell file. Omit SLACK_USER_TOKEN to
disable personal notifications. Stop the previous listener and sync worker.
Drain pending mail before switching. For the original session, move the
old `$XDG_STATE_HOME/pingpals/slack/TEAM-CHANNEL` directory into
`$XDG_STATE_HOME/panepals/external/queue/` before the first start.
Keep the destination directory name and receipts. Use ~/.local/state when
XDG_STATE_HOME is unset. Never merge or overwrite existing queues.

```sh
source ~/.pingpalsrc
panepals adapter slack
```

Run alongside the interface pane. No timer is required. Use different apps
for different sessions. Channel history recovers top-level posts only.
Personal alerts and thread replies need live delivery. Ambiguous posts
remain held for manual verification. See [external mail](../help/external.md).
