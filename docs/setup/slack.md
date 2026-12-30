# Slack adapter

One command connects a private Slack channel to the interface node in
a tmux session. Posts and thread replies reach the interface without a
mention. Replies from the interface go back to the original thread.

## 1. Set up the channel and app

Use a private channel with trusted participants. Invite the bot only to
this channel. Slack grants the bot history access to every private channel
it joins. PanePals accepts messages from the configured channel only.

1. [Create PanePals in Slack](https://api.slack.com/apps?new_app=1&manifest_json=%7B%22display_information%22%3A%7B%22name%22%3A%22PanePals%22%7D%2C%22features%22%3A%7B%22bot_user%22%3A%7B%22display_name%22%3A%22PanePals%22%7D%7D%2C%22oauth_config%22%3A%7B%22scopes%22%3A%7B%22bot%22%3A%5B%22groups%3Ahistory%22%2C%22chat%3Awrite%22%5D%7D%7D%2C%22settings%22%3A%7B%22event_subscriptions%22%3A%7B%22bot_events%22%3A%5B%22message.groups%22%5D%7D%2C%22socket_mode_enabled%22%3Atrue%7D%7D)
   in the workspace that owns the channel. If the form is empty, choose
   **From an app manifest**, select the workspace and paste the YAML below.
2. Review the two bot scopes, the `message.groups` event and Socket Mode.
   Leave **User Token Scopes** empty. Select **Create**.
3. Open **OAuth & Permissions** and install the app to the workspace.
   Review the requested permissions and select **Allow**.
4. In the private channel, send `/invite @PanePals`. If you renamed the
   bot, use its Slack name.

<details>
<summary>Slack app manifest</summary>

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

</details>

If you are reducing permissions on an existing installation, drain pending
mail and stop the adapter first. Remove the user token from its environment.
Revoke the old grants and reinstall with the manifest above. Check the
granted scopes and copy the new bot token. Keep the workspace, channel
and tmux session unchanged to preserve local delivery records.

## 2. Configure the adapter

Open [Your Apps](https://api.slack.com/apps) and select your app. Set
these three environment variables in the pane that will run the adapter.
Keep tokens out of Git and Slack messages.

| Variable | Where to get the value |
| -------- | ---------------------- |
| `SLACK_APP_TOKEN` | Open **Basic Information → App-Level Tokens → Generate Token and Scopes**. Name the token, add `connections:write`, select **Generate** and copy the `xapp-` token. |
| `SLACK_BOT_TOKEN` | Open **OAuth & Permissions → OAuth Tokens** and copy **Bot User OAuth Token** (`xoxb-`). |
| `SLACK_CHANNEL_ID` | In Slack, copy the private channel link. For `https://example.slack.com/archives/C0123456789`, use `C0123456789`. |

## 3. Start the adapter and verify delivery

Check the [external mailbox configuration](../../help/external.md) in
`panepals.md`. Open a separate pane in the same tmux session as the
interface node. Stop any other listener using this app. Slack distributes
events across [open connections](https://docs.slack.dev/apis/events-api/using-socket-mode/).
Use a separate app for each concurrent session.

```sh
panepals adapter slack
```

1. Leave the command running. In Slack, post a short text message without
   mentioning the bot. Check that it reaches the interface node.
2. Have the interface reply to the received message ID. Confirm that the
   reply appears in the original Slack thread.
3. Reply in that thread from Slack and check that the interface receives
   it. Press Ctrl-C in the adapter pane when you want to disconnect.

If nothing arrives, check the bot's channel membership, the channel ID
and **Event Subscriptions → Subscribe to bot events → message.groups**.
Verify the sender before acting on a message.

History can recover unedited top-level posts. Thread replies require a
live connection. The adapter skips its own posts, edits, deletions, empty
text and messages over 32 KiB. See [delivery and recovery](../design/slack-adapter.md).
