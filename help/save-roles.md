# Save pane roles with tmux-resurrect

`panepals save-roles FILE` takes the absolute path passed by the layout hook.
It appends one checksummed record to the fresh snapshot before comparison
with the previous save. It stores only explicit pane-local roles in pane row
order. The snapshot owns that record and its retention.

Add both hooks to tmux.conf for a fresh-server restore. Keep the single
quotes so the plugin evaluates its helpers at restore time.

```tmux
set -g @resurrect-hook-post-save-layout 'panepals save-roles'
set -g @resurrect-hook-pre-restore-pane-processes 'is_restoring_from_scratch && panepals restore-roles "$(last_resurrect_file)"'
```

Use the regular save and restore keys. The restore hook requires the plugin's
fresh-start check and runs after layout restoration. See
`panepals help restore-roles` for the matching rules.
