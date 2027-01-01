# Slack adapter

The adapter forwards direct mentions of the bot in one dedicated private Slack
channel to the interface node. Replies and new messages from the interface
appear as new channel posts.

## 1. Set up the Slack app

1. Join the dedicated private channel with the account that will install the
   app and authorize the webhook.
2. [Create PanePals in Slack](https://api.slack.com/apps?new_app=1&manifest_json=%7B%22display_information%22%3A%7B%22name%22%3A%22PanePals%22%7D%2C%22features%22%3A%7B%22bot_user%22%3A%7B%22display_name%22%3A%22PanePals%22%7D%7D%2C%22oauth_config%22%3A%7B%22scopes%22%3A%7B%22bot%22%3A%5B%22app_mentions%3Aread%22%2C%22incoming-webhook%22%5D%7D%7D%2C%22settings%22%3A%7B%22event_subscriptions%22%3A%7B%22bot_events%22%3A%5B%22app_mention%22%5D%7D%2C%22socket_mode_enabled%22%3Atrue%7D%7D)
   in the workspace that owns the channel. For manual setup, open
   [Your Apps](https://api.slack.com/apps), select
   **Create New App → From an app manifest**, then paste this YAML. Review the
   two bot scopes, the `app_mention` subscription and Socket Mode. Leave
   **User Token Scopes** empty.

```yaml
display_information:
  name: PanePals
features:
  bot_user:
    display_name: PanePals
oauth_config:
  scopes:
    bot:
      - app_mentions:read
      - incoming-webhook
settings:
  event_subscriptions:
    bot_events:
      - app_mention
  socket_mode_enabled: true
```

3. Open **OAuth & Permissions** and install the app to the workspace. Select
   the dedicated private channel at the webhook authorization prompt.
4. In that channel, run `/invite @PanePals` or use the renamed bot's Slack name.
5. In the app settings, open **Incoming Webhooks** and turn on
   **Activate Incoming Webhooks**. Reuse the webhook issued during installation
   if it targets the dedicated channel. Otherwise select
   **Add New Webhook to Workspace**, choose that private channel and select
   **Authorize**. Copy its URL from **Webhook URLs for Your Workspace** into
   the secret store. Use that same channel ID for ingress.
6. In **Basic Information → App-Level Tokens**, select
   **Generate Token and Scopes**, add `connections:write`, and generate the
   `xapp-` token.

[Slack Incoming Webhooks](https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks/)
· [Slack Socket Mode](https://docs.slack.dev/apis/events-api/using-socket-mode/)

## 2. Configure the adapter

Export these variables in the environment that starts the adapter. Keep tokens
and the webhook URL out of Git, messages, and logs.

| Variable            | Source                                                                                      |
| ------------------- | ------------------------------------------------------------------------------------------- |
| `SLACK_APP_ID`      | **Basic Information → App Credentials → App ID**                                            |
| `SLACK_APP_TOKEN`   | **Basic Information → App-Level Tokens**. Create an `xapp-` token with `connections:write`. |
| `SLACK_BOT_TOKEN`   | **OAuth & Permissions → OAuth Tokens → Bot User OAuth Token** (`xoxb-`).                    |
| `SLACK_CHANNEL_ID`  | The dedicated private channel ID from the same webhook installation.                        |
| `SLACK_WEBHOOK_URL` | The secret Incoming Webhook URL issued for that app and channel.                            |

Verify in Slack that the webhook URL and channel ID are from the same
installation for the intended channel. That operator verification establishes
the webhook's destination. On the first eligible outbound report, the adapter
pins the app, authenticated team, configured channel, mailbox destination and
a digest of the exact HTTPS webhook URL in its existing managed binding. It
holds new outbound claims if the tuple changes. Keep the mailbox and its
binding intact when reconciling a changed installation.

[Slack Incoming Webhooks](https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks/)

`BACKLOG_CWD` is optional for the adapter. If the scheduled heartbeat is
configured to run `backlog-status`, supply the canonical Backlog directory
as an absolute path. The command reads that setting for Backlog reporting.
Slack transport does not depend on it.

### 2.1. Upgrade from an existing installation

Keep the same app, channel, credentials and mailbox. Use the five variables
above. Upgrade the adapter and any PanePals CLI that receives or replies
through this mailbox before starting the new adapter. Older versions cannot
read the managed binding once it contains a webhook pin. The adapter
records the installation in its existing managed binding
before making a new delivery claim. Keep queued replies and delivery claims
in place. Leave uncertain deliveries held for reconciliation.

## 3. Start the adapter and verify delivery

Set up the [external mailbox](../../help/external.md) in `PANEPALS.md`. Open a
separate pane in the interface's tmux session and run:

```sh
panepals adapter slack
```

Keep one listener per app. Slack distributes events across its open
connections. Use a distinct app for each concurrent session.
[Slack Socket Mode](https://docs.slack.dev/apis/events-api/using-socket-mode/)

1. **Inbound mention and POP.** Mention the bot in the private channel, then
   repeat from a thread. Claim each request in the interface pane and confirm
   it matches the originating mention.
2. **Exact Slack delivery.** Reply to a claimed request ID. Confirm the reply
   is visible at channel level with a `↩︎ 返信先` link to that exact mention,
   including for a threaded mention.
3. **Scheduled heartbeat.** If configured, wait for one natural due tick.
   Claim the resulting request in the interface pane and check its occurrence
   and command results. A reply to that exact request ID should appear as a
   channel message with the reply body alone.

For a separate manual reminder check, pipe `printf '%s\n' 'Please confirm'`
into `panepals external`. A manual reminder does not establish scheduled
collection or admission. A fresh message to the configured external node
should post with its body alone.

### 3.1. Schedule a heartbeat

Install [HEARTBEAT.md](../../help/config.md) beside the runtime team
configuration with a positive `interval`. The running adapter checks this file
and schedules at most one collection at a time. It coalesces missed ticks
without replaying a backlog after downtime. Without a valid interval, manual
heartbeats and Slack mentions can still be delivered.

A scheduled heartbeat becomes a PanePals request for the interface node. Claim
it in that pane and reply to its exact ID. The verified reply posts as a new
channel message with the reply body alone. The adapter continues to receive
Slack events and sync mail while heartbeat commands are running.

List optional commands by executable name. The adapter resolves them through
trusted directories in its `PATH`, including trusted managed links. Scripts need
an absolute, trusted interpreter in their shebang. The adapter starts commands
without arguments and omits provider credentials from their environment. An
unavailable command is logged by name. If every configured command is
unavailable, the request contains the original prompt. Failures from available
commands use bounded status text.

If no mention arrives, check the app ID, channel ID, bot membership, active
Socket Mode connection, and **Event Subscriptions → Subscribe to bot events
→ app_mention**. If the mention arrives but the reply does not, check that
the URL and channel are from the same Slack installation and match the
adapter's pinned destination. Leave uncertain delivery claims in place.
PanePals preserves events it already received and
accepts Slack retries. Events missed while offline cannot be recovered from
channel history.

## 4. Change the Slack app or permissions

Stop the old listener before changing the app subscription or credentials.
Remove obsolete bot scopes and event subscriptions. Reinstall from **OAuth
& Permissions**, check the granted scopes, and refresh the bot token and
webhook URL from the same installation. Remove the old
user token from the adapter environment.
An existing token may retain removed permissions. Have the authorized
operator revoke the superseded credentials or uninstall the old app
installation as appropriate. Verify the newly granted scopes and the
installation's workspace, private channel and webhook URL generation before
starting the adapter.
[Slack app lifecycle](https://docs.slack.dev/app-management/distribution/)

Preserve the existing mailbox root, binding, sent files, and claims. A changed
installation needs authorized reconciliation before outbound work can resume.
The adapter holds legacy pending input and outbox items without verified origin.
A historical item needs an authorized reconciliation of its exact identity,
eligibility, and proof that it did not post. See the
[delivery and recovery design](../design/slack-adapter.md).
