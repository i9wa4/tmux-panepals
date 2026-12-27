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

Workspace directories follow the tmux session naming convention. Join
HOME-relative components with `--`. Keep ASCII letters, digits and single
internal hyphens. A dot becomes `_`. Other bytes, including literal underscores
and percent signs, use `%XX`. For example, `~/ghq/github.com/PIVOT-media`
becomes `ghq--github_com--PIVOT-media`. Reserved names escape the first byte.
Long names keep a bounded prefix and a hash suffix.

New workspaces use real directories. Existing workspaces keep their mail,
history, locks and old paths. The next verified operation adds a relative
symlink with the new name. Read-only operations create nothing. Count real
directories only when enumerating workspaces.

PanePals verifies the original path in `workspace.json` before sharing a
mailbox. A conflicting name, including a case collision on a case-insensitive
volume, stops the operation. Never merge conflicting directories. Lock names
retain the original encoding. Directories are private (0700) and records are
private (0600). An existing owned application root may remain 0755.

Saved logs and captures remain until the user deletes them; no automatic
expiry/rotation. Temporary publication files and completed recovery intents are
operational state, not retained logs. get-status never initializes or deletes
anything.

Historical runtime/notice-locks and runtime/input-guards are ignored and left
untouched. Current notifications use per-message attempts without a destination
lock or persisted draft guard.

The fixed external mailbox lives under `$XDG_STATE_HOME/panepals/external/`.
See `panepals help external` for activation and recovery.
