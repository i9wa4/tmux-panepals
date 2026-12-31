# send — publish mail and attempt a bounded input notification

For native messages, add `--skill <name>` once per additional procedure.
Use names from the recipient's installed catalog. The receiver deduplicates
them after common and role selections. No text in the body selects a Skill.

Invoke this PanePals control command directly for ordinary native mail and
exact-ID replies. The interface can start an external conversation with
`send --to owner` after the first exchange. Use the external name
from the topology and the exact claimed ID for replies.

Shell commands use `execute`. Execution requests use
`approve` or `decline`.

Save the exact Markdown in a file such as /tmp/panepals-message.md, then run:

```sh
panepals send --to builder --body-file /tmp/panepals-message.md
```

Required: --to <node|session:node|POP'd-message-id[,POP'd-message-id...]>.
An own-session `session:node` address follows the same local route as `node` for
any sender that can reach that node by its bare name. A different-session
address still requires the verified interface route.
No positional arguments or reply flags.
The required file is read once as 1–61440 UTF-8 bytes. It must have an
absolute path and be a regular file. The file itself cannot be a symlink.
Directories on its path may be symlinks. The resolved file must be inside
/tmp or the user's absolute TMPDIR by default. Set body_file_dirs in the
PANEPALS.md frontmatter to replace those allowed directories. PanePals never
reads a body from stdin and never moves, deletes, or rewrites the file.
JSON escaping and recovery metadata must also fit the durable-record limit,
so some bodies have a smaller limit.

Node addresses create requests requiring a reply. A POP'd request ID
automatically selects its sender and exact return route; a reply creates no new
obligation. An ordinary reply's message ID cannot be used as a reply target. To
continue after receiving a reply, start a fresh request addressed to a
configured role. At most 16 different POP'd IDs with one sender/return route can
receive one combined reply. Validate the whole set before delivery. Archives
append a versioned reply-instruction section without altering the literal user
body.

Keep both tmux session names stable until cross-session replies are complete.
For example, if session `parent` sends a request and is renamed to
`parent-renamed` before the child replies by exact ID, the archived sender name
`parent` may be absent. The error shows the archived name with control
characters escaped and labels the caller session separately. The claimed request
and its reply obligation remain, and no mail is sent.

Preserve the claimed archive. Before restoring the original name, use
independent evidence to verify the original sender's current native session
identity and check for a name collision. A tmux server restart changes the
native session identity, so an old native ID alone is insufficient. Restore
the name only when safe, or escalate the unresolved reply. After a verified
recovery, recheck the exact return route, then verify the reply counts after
delivery.

JSON: workspace, as_of, display_as_of, success, self; optional instruction,
reason, recovery_message_id, notification. display_as_of shows the same instant
in the machine-local timezone with a numeric UTC offset; as_of remains
canonical UTC. Instruction uses known own unread/inbound and outbound facts
without authorizing a retry of uncertain delivery.
A normal accepted notification is omitted. success means durable
receiver-inbox and sender-sent copies; it does not mean POP or task completion.
Confirmed non-delivery retains full failed mail; uncertainty retains a draft
and recovery identity. Do not blindly resend an uncertain operation.

The sender pastes one short hint, waits at least 600ms, then sends C-m. It
compares the whole capture-pane immediately before Enter and at least 600ms
after it. Up to four inserted/deleted lines is a small change. A larger diff
still needs new text: whitespace-only wrapping, scrolling away an old prefix,
blank redraws and small background-text changes do not establish submission.
Before retrying, observations at least 600ms apart must settle after visible
newline/reflow input or large redraws; small changing status text can continue.
This observes competing Enter activity instead of relying on each sender's
independent cooldown. There are at most three presses, within the same input
deadline; settlement may exhaust that deadline earlier. A substantial change
stops extra Enter. A newline or viewport scroll is counted as a line edit,
not a change at every later row. There are no
prompt, cursor/input-area, Codex/Claude or other provider rules. Screen change
is a retry heuristic and cannot prove submission, POP, understanding or a
response. An exhausted or unobservable attempt reports unknown, leaving durable
mail intact.

There is no destination notification lock or persistent input guard. Independent
senders may paste into one terminal; each uses the same bounded observation
procedure, and the last sender can submit the collected hints. Message-ID
attempt records still prevent re-pasting the same uncertain message. Old guard
and lock files remain untouched and cannot block fresh messages. Short mailbox
transaction/claim locks remain. Human drafts and unrelated writers are not
exclusively controlled. Shell prompts, tmux input modes and changed native
ownership/geometry stop input. Notification input has a five-second budget;
total post-commit work remains bounded to eight seconds. A separate bounded
session snapshot never changes delivery success. Send does not wait for a reply.

For the operating procedure, run `panepals skill panepals-send-message`
and read the matching references.
