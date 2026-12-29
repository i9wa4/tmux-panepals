# Directories — private mail and event-triggered observations

${XDG_STATE_HOME:-$HOME/.local/state}/panepals/

```sh
locks/<workspace>.lock
<workspace>/workspace.json
<workspace>/runtime/binding.json
<workspace>/runtime/notices/<message-id>.json
<workspace>/runtime/observations/       native session captures and index
<workspace>/agents/<role>/draft/ inbox/ read/ sent/ failed/
<workspace>/agents/<role>/read/<id>.pop.json
<workspace>/agents/<role>/failed/<id>.failure.json
<workspace>/agents/<role>/executions/   audit, decisions and active waiter records
<workspace>/transactions/              interrupted file-operation recovery
```

Workspace directory names start with the first Unicode code point of each
lexical HOME component, then include the complete HOME-relative components.
Join the encoded components with `--`. Keep ASCII letters, digits and single
internal hyphens. A dot becomes `_`. Other bytes, including literal underscores
and percent signs, use `%XX`. With HOME `/Users/daikimawatari`, the directory
for HOME is `U--d` and `~/ghq/github.com/PIVOT-media` becomes
`U--d--ghq--github_com--PIVOT-media`. The filesystem guards reserve app-owned
names and bound long names. Case and Unicode bytes are preserved in the label.

Before upgrading an existing store, plan an offline migration using the
[workspace directory migration](../docs/development/workspace-directory-migration.md)
procedure. A verified mutation refuses to initialize a replacement when it
finds old workspace state requiring migration.

PanePals verifies the original path in `workspace.json` before sharing a
mailbox. A conflicting name, including a case collision on a case-insensitive
volume, stops the operation. A verified visible path can supply the first label.
Later spellings of the same canonical root reuse its real directory. Never merge
conflicting directories. Lock names retain the original encoding. Directories
are private (0700) and records are private (0600). An existing owned application
root may remain 0755.

Saved logs and captures remain until the user deletes them; no automatic
expiry/rotation. Temporary publication files and completed recovery intents are
operational state, not retained logs. get-status never initializes or deletes
anything.

Historical runtime/notice-locks and runtime/input-guards are ignored and left
untouched. Current notifications use per-message attempts without a destination
lock or persisted draft guard.

The fixed external mailbox lives under `$XDG_STATE_HOME/panepals/external/`.
See `panepals help external` for activation and recovery.
