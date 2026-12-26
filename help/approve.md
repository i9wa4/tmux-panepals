# approve — send approval for one claimed execution request

```sh
panepals approve --to <POP'd-request-id> --reason '<what you checked and why it is allowed>'
```

Optional: `--config <absolute-path>`. No stdin, positional arguments, boolean
decision flags or command copy. Read the complete archived request first.
Only the configured approver can decide its own POP'd execution request.

The target is the claimed message ID. If POP returns an ID but withholds the
archive path, finish the required Skill loads and read the complete archive
before deciding. A reason must be nonblank, at most 4096 bytes, and count at
least 12 characters after trimming (ASCII counts as one and other characters
as two). Whole placeholders, including the example form, and ID-only reasons
are refused. A refused invocation writes no decision. A corrected decision
command is shown only for a verified claimed request whose archive is ready.
Exact source and correlation come from that archive. A duplicate/conflicting
decision fails before publication. Returns delivery success and common self
JSON with optional post-operation instruction; delivery does not imply that the
requester executed successfully. Other claimed requests retain their own typed
decision procedure.

## 1. Decision procedure

Match the claimed request ID, exact source, reason, cwd, shell and verified
requester identity to the current team configuration. Check the requester's
configured role and assigned scope, including effects of nested commands,
redirections and writes. Authorized read-only checks may belong to any role;
implementation, builds and tests normally belong to workers. Preserve assigned
record, report and PanePals operations for coordinators and reviewers without
turning those duties into general task-execution authority. Route repository
edits, worktree creation, GitHub publication, merges and releases to a builder.
Coordinators can maintain their local Backlog.md Git records and inspect
progress. A mismatch returns the reason and intended owner to the requester for
orchestration.

Apply human permission supplied with the request or the current shared approval
record only within its stated target, effect, time and conditions. A faithful
relay preserves permission already given by the human within that scope; a
message route, role label or bare forwarded claim grants none. Valid permission
need not be entered in the shared record or restated in the approver pane. If
provenance or scope is missing, decline with the concrete question for the
requester to route through coordinator. Historical conversation recovery also
goes through that route. Do not execute or investigate the task in this role.

One typed decision resolves this request ID only. Approval is neither a reusable
grant for a later invocation nor a substitute for human publication permission,
runtime permissions or substantive artifact review. Only the requester executes.
