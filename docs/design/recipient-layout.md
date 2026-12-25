# Recipient message layout

## 1. Why vary the order?

Agents have read only the tail of a claimed archive, starting at Sender
Message. That shortcut skips the recipient's role, available Skills and reply
obligations. A separate worktree incident showed that delivering the right
Skill description does not establish that the agent consulted it or verified
the chosen path. See [partial reads](https://github.com/i9wa4/tmux-panepals/issues/1169)
and [worktree placement](https://github.com/i9wa4/tmux-panepals/issues/1190).

Varying the order removes the reliable shortcut of reading the last section.
It may also put instructions after a reader's stopping point. This is a
hypothesis about reader behavior. PanePals cannot infer comprehension from
a file read or guarantee Skill use by changing presentation.

## 2. What moves together?

Keep Metadata and Reading Instructions first so a reader encounters identity
and the full-read requirement immediately. Give each remaining responsibility
an H2. Keep lists, role contracts and reply examples with their parent. This
resolves the [heading hierarchy question](https://github.com/i9wa4/tmux-panepals/issues/996)
without changing the configuration grammar. Source chapter numbers would
suggest an order that no longer applies.

Rank each present section by SHA256 of the message ID, a zero byte and the
section key. The keys are `common`, `skills`, `role`, `contacts`, `guidance`
and `body`. The sender text has no influence on the ordering. A retry or a
second reader sees the same saved layout. Shuffling at read time would give
different readers different evidence and require a separate viewer.

## 3. How do we preserve literal bytes?

A sender can include headings, delimiters or unfinished code examples. Use a
fence longer than matching line prefixes for display. Keep the opening and
closing fences in generated text. Never scan sender Markdown to extract it.

A v1 prefix can only place the body last. Context v2 records the insertion
offset in bytes. If the payload after the header is N bytes and the generated
context is C bytes, extract N minus C bytes starting at `body_offset`. Join
the surrounding bytes to recover the context. Hash the decimal offset, one
line feed and the recovered context. This binds the boundary to the context
even for an empty body. The digest checks consistency and grants no authority.

Keep the existing size limits and exact message and approval references.
Upgrade readers together before enabling v2 writers. Earlier binaries cannot
decode v2 mail. Rolling back the layout must retain v2 decoding for saved
mail and in-flight recovery. See the [archive contract](../../help/recipient-markdown.md).

## 4. How will we judge the change?

Compare fixed and varied order on the same tasks with the same wording,
headings, model and runtime. Include a worktree request, an approval and an
ordinary reply. Record whether the complete archive reached the agent,
whether it consulted the applicable Skill, and whether it verified the
result. For a worktree, check the actual path and the evidence the approver
used. Track missed obligations and extra reads by body position.

The automated checks cover layout, byte preservation and recovery. They
cannot measure the [effect on Skill use](https://github.com/i9wa4/tmux-panepals/issues/1233).
If missed obligations increase or extra reads buy no improvement, keep the
simpler hierarchy and return to a fixed order.
