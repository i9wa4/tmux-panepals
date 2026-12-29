# execute — run exact source in a fresh interactive shell

Save the exact command source in an allowed regular file, then submit it with
a concrete reason. For example, save the single line rg --files help | head -n 2
in /tmp/panepals-command.sh and run:

```sh
panepals execute --reason 'Inspect help file names' --body-file /tmp/panepals-command.sh
```

The source comes only from the file. [The same file rules as send](send.md)
apply. The command reads the file once without modifying it. The exact source,
reason, caller directory, and resolved shell form the execution request.
A configured approver's exact decision is required when that approver is
present. A denial is not approval. See [execution](execution.md) for the
full approval and execution process.

Use `panepals send` directly for messages and replies. If the client denies
that direct send, report an environment blocker. This command does not
authorize a different mail path.
