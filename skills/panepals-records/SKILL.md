---
name: panepals-records
license: MIT
description: |
  USE FOR: Recording scoped human approval decisions in shared approvals.md,
  or recalling earlier PanePals exchanges after resumption and handoffs.
  DO NOT USE FOR: New-mail intake or mailbox-status checks alone.
---

# PanePals records

Read [records](references/records.md) when writing the shared approval record.
Read [recall](references/recall.md) when reconstructing your own earlier
PanePals exchange after lost context. Recall is read-only and does not POP or
send. If the current conversation and trusted task record suffice, no
historical search is needed. The top-level coordinator alone writes the shared
approval record; other roles may read it.
