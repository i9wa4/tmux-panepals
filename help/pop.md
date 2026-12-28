# pop — claim one own unread message

```sh
panepals pop
```

stdout is always JSON. A claim has a `message_id`. If `next_skill` is
present, `markdown_absolute_path` is null. Run the command in `instruction`
until it gives the archive path. A ready claim has the path directly.
An empty POP has no message ID and a null path. After an error with an ID,
resolve the reported problem and resume with `panepals skill load <id>`.

No message ID, capture toggle or other positional argument is accepted. JSON:
workspace, as_of, display_as_of, success, markdown_absolute_path, self; optional
reason. A claimed message also has display_created_at from its validated
archived created_at. Display fields use the machine-local timezone with a
numeric offset; canonical as_of, message ID and path remain UTC/unchanged. A
non-null archive path also includes this instruction with the actual path:

> Read the complete file by running `cat '<markdown_absolute_path>'` directly
> through EOF. Do not use `execute-heredoc` for this read.

Claude Code reads files with its Read tool, and shell output can be cut, so the
Read tool is the reliable way to read the whole archive there. In Claude Code
(`CLAUDECODE=1`), the instruction names that tool instead:

> Read the complete file by calling the Read tool on `<markdown_absolute_path>`
> with no offset or limit, through EOF. Do not use `execute-heredoc` for this
> read.

A successful empty POP omits archive-reading and immediate repeat-POP advice
because there is no file to read or immediate POP to repeat. A failed POP also
gives no immediate repeat-POP advice; if it returned a committed archive path,
that archive still requires full reading. A successful empty POP has
markdown_absolute_path=null. A claimed message has an existing absolute read
path and a durable matching .pop.json receipt. The path remains valid after
claim; failed stdout cannot resurrect delivery. Known positive inbound
obligations may still produce response guidance on empty or failed POP.

Run `panepals pop` by itself. Keep its short JSON separate from longer
tool output. If caller output hides a committed claim's ID or archive path,
use only the exact matching `.pop.json` receipt in your verified own `read`
directory to recover the ID and locate the archive. Follow the same claim's
Skill and direct archive-reading instructions. If the receipt cannot be
matched, leave the claim unresolved. Do not guess or claim again to recover it.

A truncated view, summary, notification or metadata cannot replace the complete
archive. Read through EOF before acting on the message. Each message includes
the common recipient instructions so role, routing, and reply rules travel with
the sender request.

Read that complete Markdown through EOF, including its generated reply
instructions. The notification does not select the POP result.
No FIFO ordering is promised. POP does not close reply obligations. Both a
claim and a valid empty POP trigger a bounded snapshot of the caller session.
Missing diagnostics are null and never change the claim's success.

self.unread_count counts inbox messages remaining after this POP. When it is
known and positive, instruction names that count and asks you to fully read
and handle this archive, then POP the next message without another notification.
Continue only while the latest operation reports a positive count. Stop on
zero, unknown or an empty POP; do not poll an empty inbox.
