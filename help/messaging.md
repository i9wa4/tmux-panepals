# Messaging syntax

New request:

Choose a fresh delimiter absent as a complete body line for each send; see
`panepals help send-heredoc`.

```sh
panepals send-heredoc --to builder <<'PANEPALS_BODY_7f4c39b2'
Literal Markdown body.
PANEPALS_BODY_7f4c39b2
```

Reply to an original reply-required request after POP and a full archive read:

```sh
panepals send-heredoc --to <actual-POP-request-id> <<'PANEPALS_BODY_a9d2e806'
Response.
PANEPALS_BODY_a9d2e806
```

An exact reply derives its return route and creates no new obligation. An
ordinary reply's ID cannot be a reply target; continue with a fresh request to
a configured role. See help send-heredoc for combined replies, output and
notification semantics.

## 1. Result guidance

A result can include `instruction` alongside its operation status. Follow
the exact claimed archive and response contract before starting another
POP. Continue while the latest result reports a positive
`self.unread_count`. Stop on zero, unknown, a failed POP or an empty POP.
If a result returns an exact claim ID and continuation instruction, follow
that continuation for the same claim even when the result ends inbox draining.
A supplemental refresh warning leaves the reported operation result intact.

A positive `self.inbound_count` means exact reply references are outstanding,
including for unread requests. Check whether a separate answer already
exists. Keep unfinished work pending until there is evidence or a concrete
blocker. Use [approve or decline](execution.md) for typed execution requests
and follow the claimed archive’s exact response instructions for external mail.
Configured external mail rejects decision filenames. The native execution
approval commands apply only to their own typed requests. When only a
sent request is awaiting an answer, wait where an answer is still needed
and continue independent work. None of these counts establishes completion.

## 2. Time values

IDs, archive paths, receipts and stored operation times use their original
UTC values. Results that include `display_as_of` show the same operation
instant in local time with a numeric offset. A claimed POP can also show
`display_created_at` from the exact message's validated creation time.
Use canonical fields and exact IDs for machine parsing, ordering and
reply targets. A displayed time does not change the saved snapshot or
archive. See [POP](pop.md) and [saved status](get-status.md).
