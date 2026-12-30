# External mailbox

The interface node exchanges messages with one external contact. The standard
configuration uses this edge in `panepals.md`.

```mermaid
graph LR
    owner --- coordinator
    class owner external_node
    class coordinator interface_node
```

Rename both occurrences of `owner` to change the contact. It has no pane or
role section and connects only to the interface. The default name is `owner`.
Only the verified interface can start a conversation.

Save the message in an allowed file before sending.

```sh
panepals send --to owner --body-file /tmp/panepals-message.md
```

Claim incoming messages with `pop`. Reply using the claimed ID as `--to` and the
absolute `--body-file` path. External text cannot approve execution. A saved
outgoing message confirms local publication only.

## 1. Slack adapter

Start in a separate pane of the session with a verified interface.

```sh
source ~/.pingpalsrc
panepals adapter slack
```

Export SLACK_APP_TOKEN, SLACK_BOT_TOKEN and SLACK_CHANNEL_ID.
SLACK_USER_TOKEN is optional for personal links. Use a private channel.
The foreground process handles reconnects, incoming mail and outgoing
reports. Stop it with Ctrl-C. Use one adapter per session and a different
Socket Mode app per concurrent session. Sharing an app splits events.
See [Slack setup](../docs/slack.md) for permissions and migration.

For local reminders pipe UTF-8 text to `panepals external` after binding.
No Slack credentials are needed for reminders.

## 2. Storage

Mailboxes live under `~/.local/state/panepals/external/` by session hash.
An existing binding keeps its original root. Setting
`XDG_STATE_HOME` changes the prefix before `panepals/`. Incoming files move
from `inbox/` to `read/` on intake. Outgoing Markdown appears in `outbox/`.
Keep directories private (0700) and files private (0600).

The first successful exchange records a persistent binding to one workspace,
session, interface and destination. To switch, stop the adapter, reconcile
outstanding mail and archive the entire external directory before reconnecting.
Remove legacy external mailbox fields from custom configurations. If an old
workspace named `~/external` occupied this directory, stop its processes and
move that workspace state to the sibling `%65xternal` before using the adapter.

## 3. Adapter protocol

Run `panepals external DESTINATION` in the interface session. Use a stable
destination ID of up to 96 ASCII letters, digits, underscores or hyphens
starting with a letter or digit. Send one JSON object on stdin per invocation.
The command prints a JSON response and exits.

```json
{"name":"event-123.md","body":"Review the latest changes."}
```

Reuse the same filename and exact body on retry. Use a unique basename with
letters, digits, underscores or hyphens and a `.md` suffix (128 bytes total).
The body must be 1 to 32768 UTF-8 bytes. PanePals writes the inbox file and
runs intake. Sending `{}` also scans the inbox and returns retained reports.
Responses contain `Root` and `Reports`. Deduplicate by report `ID`, post `Body`
and use `SourceFile` to correlate replies unless `Fresh` is true. Treat process
failure as uncertain delivery and reconnect with the same destination.

## 4. Outbound delivery state

Adapters that track delivery use the bound root's `.lock`. Finish the native
`panepals external` invocation before acquiring that lock. While holding it,
check the report's exact `outbox/<id>.md` bytes and create
`outbox/.<id>.claim` durably before dispatch. The claim contains the file's
SHA-256 as 64 lowercase hexadecimal characters followed by a newline.

After a confirmed application response for the report, move the original
file to `sent/<id>.md` under the same lock and sync both directories before
removing the claim. Preserve any existing sent file. Keep the claim when
the delivery outcome is unknown and reconcile the exact route, ID and bytes
before retrying. PanePals preserves retained native reports and suppresses
outbox regeneration while the matching claim or sent file exists.
