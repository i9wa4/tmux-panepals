# decline — send rejection for one claimed execution request

```sh
panepals decline --to <POP'd-request-id> --reason 'why'
```

Optional: `--config <absolute-path>`. No stdin, positional arguments, boolean
decision flags or command copy. Read the complete archived request first.
The same ownership, exact-correlation and one-decision rules as
approve apply. Decline accepts a nonblank reason of 1 to 4096 bytes. Use the
claimed message ID and finish any required Skill loads before deciding. A
successful rejection delivery has success=true;
the waiting requester reports executed=false with the approver's reason.
The result may include the same self-derived instruction as approval; it does
not turn another typed request into an ordinary reply.

State the exact missing authorization, provenance, context or role/scope
mismatch and the intended owner or question. The requester routes it through
coordinator and, after a matching answer or corrected scope returns, submits a
new typed request. A declined ID remains declined; unchanged rejection is not
retried. See `help approve` for the common decision procedure.
