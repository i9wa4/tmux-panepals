# github-sync [--config <absolute-panepals.md>] ISSUE_URL

One bounded pass between one GitHub Issue and the interface's mail, then exit.
Run it from the interface pane, or start the scheduler from an ordinary tmux
pane in the same workspace and session:

```sh
panepals daemon -- github-sync https://github.com/OWNER/REPO/issues/NUMBER
```

With the embedded configuration, PanePals derives a private mailbox from the
verified workspace, tmux session name and `interface_node` (normally
`coordinator`). No configuration file is required. From the interface pane,
use `pop` to receive Issue comments, `send-heredoc --to <claimed-message-id>`
to reply, and `send-heredoc --to remote` to start a conversation. Without the
daemon or a separate scheduler, `github-sync ISSUE_URL` runs only when invoked.

For a bound Issue, the embedded interface's “You can talk to” list shows
`remote` as a GitHub Issue contact with the exact URL. A new message sent
with `send-heredoc --to remote` queues for that URL. The send result includes
`github_issue_url`, and the next successful sync posts the comment. Someone
with access can start a request by adding a comment to the Issue and read the
reply in the same thread.

When PanePals loads a `panepals.md` file, `github-sync` uses that file's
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

Only those are posted. A report that answers a comment of another Issue or one
seen before this Issue's first run, and any other report without a source
comment, are never posted; each is named once on stderr and then left alone.
New `remote` messages post only to the Issue recorded when queued and only
if sent during the current claim. Older messages without a recorded Issue
must also have been sent after the Issue's first run. Replies stay with the
Issue that delivered the original comment.

`send-heredoc --to remote` for a new message fails at once with "no Issue is
bound yet; run github-sync ISSUE_URL first" until a `github-sync` run has
claimed the binding (next section). Nothing waits unaddressed. Replying to a
claimed message by its exact ID does not need the claim file.

The first run for an Issue marks the newest existing comment seen without
delivering the existing comments. It can post a fresh message queued for the
current claim.

## 2. Local state and recovery

The embedded configuration keeps the private mailbox under
`$XDG_STATE_HOME/panepals-github-sync/` (default `~/.local/state`). Its
directory name is derived from the verified workspace, session name and
interface role, so replacing their tmux panes keeps the same mailbox and Issue
claim.

One file per Issue under `$XDG_STATE_HOME/panepals/github-sync/OWNER/REPO/`
(default `~/.local/state`): the last seen comment, the ETag with the exact URL
it belongs to, a not-before time, the comments this Issue delivered, the
posted replies (report id to comment id), the replies being posted and the
reports left unposted. The directory is private (0700), files are 0600
and updates are atomic. Posted replies are recognised by comment id from this
file; nothing visible in a comment marks it.

A reply is recorded as pending before it is posted. If a pass ends with an
uncertain result, the next pass looks for a comment with the same text among
the comments it fetches (line endings and surrounding whitespace ignored). A
match marks the reply posted; otherwise it is posted again. A refusal by GitHub
(a 4xx answer) means it was not posted, and is reported as an error. A reply
whose post gets an HTTP 5xx answer stays pending and is matched the same way
after a minute.

## 3. One Issue per binding

The first `github-sync ISSUE_URL` run on an external binding claims it for that
Issue. The claim is one small file, `bindings/<binding-key>.json`, next to the
per-Issue state files (private, 0600, written atomically); it holds the Issue
URL and when the claim was made (`claimed_at`), and is not part of
`panepals.md` or the channel root. A claim file from an earlier version has no
`claimed_at`: its modification time stands for it, and the next run for the
same Issue writes that same time into the file, atomically, so the cutoff for
posting does not move. Every later run is
checked against it: the same Issue continues, and a different Issue exits 1
at once with an error that names the claimed Issue and the file, before any
request to GitHub or any change to the channel.

There is no release command. To switch Issues, remove that one claim file. The
old Issue's state file stays where it is, including replies still pending
there; nothing is moved to the new Issue, and a reply is never posted to an
Issue other than the one that delivered the comment it answers.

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
- Replies are matched by text after an uncertain post. A GitHub-side rewrite of
  the text, or two replies with identical text, can lead to a repeat or a
  mismatch.
- Comments created between the first run's fetch and its state write count as
  seen.
- Reports are posted in the order the mail archive lists them.
- Messages sent before the current claim was made are not posted.
- Each message sent to `remote` adds a file to the interface's sent mailbox,
  which brings the limit below closer.
- Known limit: each pass runs the channel's intake and report listing. They
  read the interface's whole sent mailbox (every message it has sent, not only
  reports), the channel transport's sent mailbox and the channel's `read/` and
  `inbox/` folders, so a pass gets slower as that history grows and fails once
  any of them holds more than 2048 entries. `channel-sync` has the same limit,
  and the report command agents use also reads the interface's whole inbox and
  read mailboxes with it. A fix is a separate follow-up
  ([GitHub Issue bridge](https://github.com/i9wa4/tmux-panepals/issues/1076)).
- No end-to-end run against a live Issue is part of the tests. After merging,
  do one manual run against a private test Issue before relying on the daemon.
