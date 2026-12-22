# sync-gh-issue [--config <absolute-panepals.md>] ISSUE_URL

One bounded pass between one GitHub Issue and the interface's mail, then exit.
Run one pass from the verified interface pane with only the Issue URL. Do
not pass `--to`; the interface role comes from the verified pane. To start a
scheduler, invoke `daemon` from an ordinary tmux pane in the same workspace
and session:

```sh
panepals sync-gh-issue https://github.com/OWNER/REPO/issues/NUMBER
panepals daemon -- sync-gh-issue https://github.com/OWNER/REPO/issues/NUMBER
```

With the embedded configuration, PanePals derives a private mailbox from the
verified workspace, tmux session name and `interface_node` (normally
`coordinator`). No configuration file is required. From the interface pane, use
`pop` to receive Issue comments, `send-heredoc --to <claimed-message-id>` to
reply, and `send-heredoc --to remote` to start a conversation. Without the
daemon or a separate scheduler, `sync-gh-issue ISSUE_URL` runs only when
invoked.

For a bound Issue, the embedded interface's “You can talk to” list shows
`remote` as a GitHub Issue contact with the exact URL. A new message sent
with `send-heredoc --to remote` queues for that URL. The send result includes
`github_issue_url`, and the next successful sync posts the comment. Someone
with access can start a request by adding a comment to the Issue and read the
reply in the same thread.

When PanePals loads a `panepals.md` file, `sync-gh-issue` uses that file's
external binding. See `panepals help external-filesystem-channel` for the
binding fields and the standalone filesystem channel commands.

Use a private repository for the GitHub mailbox. Manage which people and
integrations can comment in GitHub. PanePals accepts requests from anyone who
can comment on the Issue. Execution approvals and decisions use their existing
local procedures.

Before each comment request, including each page and each post, GitHub must
report that the repository is private. Set the repository to private before
binding it to the interface.

## 1. One pass

1. Fetch comments updated since the newest one already seen
   (`since`, one conditional request; an unchanged answer, HTTP 304, ends the
   fetch) and page only when a page is full.
2. Each new comment, by id, becomes the channel file `<comment-id>.md` with the
   comment text unchanged. The file name makes a repeat harmless. Empty
   comments are skipped. An over-long comment (more than 32768 bytes), one that
   is not UTF-8 or contains NUL stops the pass with an error naming it.
3. Run the same intake as `channel-sync`.
4. Post each retained interface report that answers a comment this Issue
   delivered, once, as a comment: the line `to <URL>` (the comment it
   answers), a blank line, then the report text
   ([Issue Reply Protocol](https://github.com/i9wa4/formforth/issues/79)). A
   message the interface sent to `remote` without answering a comment is posted
   the same way, with the Issue's own URL after `to`.

Only those are posted. A parent reply needs the original Issue recorded with
the incoming comment and a committed delivery receipt for that Issue. A queued
reply from another Issue, a legacy reply without confirmed attribution, and a
report without a source comment are held and named once on stderr. New
`remote` messages post only to the Issue recorded when queued during a live
reservation. Legacy messages without a recorded Issue are held.

`send-heredoc --to remote` for a new message fails at once with "no Issue is
bound yet; run sync-gh-issue ISSUE_URL first" until a `sync-gh-issue` run has
reserved the workspace and session for an Issue (next section). Replying to a
claimed message by its exact ID retains that message's original Issue.

The first run for an Issue marks the newest existing comment seen without
delivering the existing comments. It can post a fresh message queued for the
current claim.

## 2. Local state and recovery

The embedded configuration keeps the private mailbox under
`$XDG_STATE_HOME/panepals-github-sync/` (default `~/.local/state`). Its
directory name is derived from the verified workspace, session name and
interface role, so replacing their tmux panes keeps the same mailbox.

One file per Issue under `$XDG_STATE_HOME/panepals/github-sync/OWNER/REPO/`
(default `~/.local/state`): the last seen comment, the ETag with the exact URL
it belongs to, a not-before time, the comments this Issue delivered, the
posted replies (report id to comment id), the replies being posted and the
reports left unposted. The directory is private (0700), files are 0600
and updates are atomic. Posted replies are recognised by comment id from this
file; nothing visible in a comment marks it.

A reply is recorded as pending before it is posted. If a pass ends with an
uncertain result, that receipt stays pending until a confirmed comment ID is
available. Text alone cannot prove which POST created a comment, including
when the comment was edited before the next pass. The posting account and
attempt time are saved before POST. Local time cannot safely exclude a comment
because GitHub timestamps have different precision and may have clock skew.
A new comment without a verified different author is held with its ID and
bounded first unmodified body snapshot before the cursor advances. Later edits
never replace that snapshot
or turn it into a confirmed reply. Legacy attempts with missing evidence stay
uncertain. The pass does not send the pending reply again; comments clearly
outside every uncertain attempt and independent reports continue.
Legacy posted IDs without the original session identity remain readable, but
cannot route a reply to a native sender on name or binding alone. A refusal by
GitHub (a 4xx answer) means the reply was not posted and is reported as an
error.

## 3. One Issue per workspace and session

The reservation registry under `$XDG_STATE_HOME/panepals/github-sync/` records
one canonical Issue for each verified workspace and tmux session. An active
reservation is renewed during a pass and expires after 15 seconds without a
renewal. Another Issue can then reserve the same workspace and session. A
live reservation for a different Issue stops the pass before delivery or a
post. PanePals takes Issue state locks before the verified workspace lock and
a short registry lock, and writes the registry atomically.

The old per-binding claim file is read during migration; an ambiguous or
conflicting legacy claim is held for reconciliation. Per-Issue state and
delivered mail stay with their original Issue when a reservation changes.
An incoming comment's Issue is stored before its channel file is published.
The same comment filename cannot be reassigned to another Issue in that
mailbox, even if the reservation has moved.

## 4. Exit status and output

- Success with nothing to report prints nothing and exits 0. A pass that
  delivered or posted prints one JSON line with the counts.
- A rate limit (HTTP 429, or 403 with Retry-After or an exhausted limit) or an
  HTTP 5xx answer, while checking repository visibility, fetching comments or
  posting a reply, stores a
  not-before time (Retry-After, else the reset time, else one minute; one
  minute for 5xx), prints one line to stderr and exits 0. Runs before that
  time print the same kind of line and exit 0. A rate-limited post counts as
  not sent; a 5xx post keeps the reply pending.
- When launched by the daemon, an Issue state lock conflict or exhausted
  workspace lock wait logs the contention and defers work to the next
  scheduled pass. A direct invocation still returns the error. Mixed errors
  (for example a failed reservation renewal) remain fatal.
- Any other failure exits non-zero with the reason: a missing or logged-out
  `gh`, an unknown Issue, a refused request, a post whose request got no HTTP
  answer at all (the reply stays pending), an unreadable state file.

GitHub is reached only through the `gh` command with your existing login. The
request body goes through stdin; PanePals stores no token.

## 5. Limits

- It works only while the machine is on and the command is being run.
- A comment edited after it was delivered is not delivered again.
- The Issue's own body is not read, and approving or declining a pending
  decision is not available over GitHub.
- An uncertain post is never confirmed from comment text alone. One or more
  identical comments require manual reconciliation, without a duplicate POST.
- Comments created between the first run's fetch and its state write count as
  seen.
- Reports are posted in the order the mail archive lists them.
- Messages sent before the current reservation was made are not posted.
- Each pass validates the full interface sent mailbox and the binding's
  transport sent mailbox, then scans channel `read/` and `inbox/`. These lanes
  use fixed-size directory batches instead of a 2048-entry cap. The pass can
  still take longer as history grows and can stop at its deadline; it does not
  remove or move old mail. Only matching reports and incoming binding records
  are retained after validation. Other transport operations still have their
  own limits, and status aggregation has a separate 16384-entry cap.
- No end-to-end run against a live Issue is part of the tests. After merging,
  do one manual run against a private test Issue before relying on the daemon.
