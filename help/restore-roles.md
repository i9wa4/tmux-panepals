# Restore pane roles with tmux-resurrect

`panepals restore-roles FILE` reads an absolute snapshot path, including
the plugin's `last` link. Use the hooks in `panepals help save-roles` on a
fresh server with a single bootstrap pane. Use trusted snapshots only.
The checksum detects accidental changes. It does not authenticate the file.

The command matches each saved session name, window index, pane index and
working directory. It checks all assignments before setting local options.
Missing records, conflicts, linked windows, dead panes and ambiguous matches
fail the check. Existing roles are never overwritten. Keep the layout still
until restore finishes. An interrupted tmux write may leave partial results.

Pane IDs are local to the current server. Titles, processes and layouts stay
under tmux-resurrect control. Mail routing and approval checks still apply.
Both commands require TMUX, take no config and exit silently on success.
Errors go to stderr and return a nonzero status.
