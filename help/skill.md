# skill — read installed procedures

```sh
panepals skill
panepals skill <name> [reference]
panepals skill load <message-id>
```

Use `panepals --config <absolute-path> skill ...` for an explicit configuration.
The first form lists the configured catalog. The second reads SKILL.md or one
reference by stem, filename or `references/<stem>.md`. These need no tmux.
A direct read does not advance a claim.

After POP, run the exact suggested command in the receiving pane. Each load
writes one complete installed SKILL.md to stdout, then the next command or
the instruction to read the archive. Keep the same ID after interruption.
An already completed load returns the reading instruction again. If a
required package is missing, restore it under the configured skill_path
and retry that ID. Do not claim another message to resume this one.

A successful write records delivery only. The client can still truncate
output. Treat incomplete results as incomplete and reread the affected Skill.
See `panepals help skills` for installation and reload behavior.
