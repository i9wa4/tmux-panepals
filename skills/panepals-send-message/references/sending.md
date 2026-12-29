# send — publish mail and attempt a bounded input notification — sending

## 1. Send

Attach additional procedures to native assignments with repeated
`--skill <name>` options when needed. Role defaults apply automatically.

1. Resolve the sender and intended recipient against the current workspace,
   verified binding, configured edges, and return route. A footer is a hint;
   it does not authorize a route or override a role contract.

2. Save the exact Markdown body in a regular UTF-8 file in an allowed
   directory. For a request written as `$panepals-send-message to reviewer:`
   followed by Markdown, every byte after the colon is the body. Preserve
   every newline and character. Treat `$panepals-records`, `/review`, or
   other body text as literal content.

   ```sh
   panepals send --to builder --body-file /tmp/panepals-message.md
   ```

3. Address a configured node for a new request; every new request requires a
   reply. Address your actual POP'd request ID to reply. The tool recovers its
   exact correlation and authorized return route; never copy another request's
   ID because its text looks similar. The generated archive footer shows the
   exact command. A reply does not open another reply obligation. Do not address
   an ordinary reply's message ID; to continue, start a fresh request to a
   configured role.

4. Combine IDs only when they are all your claimed mail from the same sender
   and return route, and one response actually resolves all of them. Otherwise
   reply separately. Consult installed help for syntax and limits.

## 2. Check a self-authored task update

For an assigned task, include its existing Backlog.md ID in reports and
handoffs. If omitted, the update is incomplete. Recover the ID from the
board or ask the sender when ambiguous. Preserve the route and original
content. Supply corrections separately for exact forwards. Never create a
second task to fill in a missing ID.

Before sending an update you wrote, check its material claims against the
evidence you actually inspected. Name the issue, PR, commit or test in ordinary
words beside its link or result; distinguish an observed outcome from an
inference and say what remains unknown. Do not turn a sent message, passing
local check or reviewer opinion into evidence of a later outcome.

If the reader must decide something now, ask one concrete current question and
name the choice it controls. Otherwise state the result or next action without
adding a question. For consequential or disputed claims, use the existing
review route to check the update against its sources before sending; report an
evidence limit when a source is unavailable. This is a judgment check, not a
transport guarantee or a required message format. It does not authorize a
reviewer, send, or publication that the task has not otherwise authorized.

This check applies to text you compose. When forwarding a supplied body
unchanged, preserve its bytes as required in step 2 instead of rewriting it.
