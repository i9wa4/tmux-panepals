---
name: tmux-operations
license: MIT
metadata:
  version: "1.0.0"
description: |
  USE FOR: Inspect or monitor live tmux panes, verify targets, or send authorized terminal input. DO NOT USE FOR: Messaging agents, starting tmux, restoring sessions or changing personal settings.
---

# Live tmux panes

Use PanePals messaging for agent communication. Only inspect or control a
terminal within the authorized task. Never use direct input or a buffer to
bypass approval. Leave server startup and session recovery to the user.

## 1. Verify the target

Run each command separately. Use the same server socket throughout. Replace
`%33` with the requested pane ID.

```sh
tmux list-sessions -F '#{socket_path} #{session_id} #{session_name}'
tmux list-windows -F '#{window_id} #{window_name}'
tmux list-panes -s -F '#{session_id} #{window_id} #{pane_id} #{pane_current_command}'
tmux display-message -p -t %33 '#{socket_path} #{session_id} #{window_id} #{pane_id} #{pane_pid} #{pane_current_command}'
```

For another session, give both list commands its exact ID with `-t '$2'`.
Check the server, session, window, pane and foreground process before reading
or sending. Recheck after changes. Stop on a missing or ambiguous target.
Titles and working directories alone cannot identify a replacement.

## 2. Monitor without sending input

```sh
tmux capture-pane -p -t %33 -S -20
```

This reads up to 20 history lines plus the visible screen. Limit captures to
what you need and redact secrets. Sample again at intervals appropriate to
the job. Leave the foreground process alone. Verify completion with an exit
status, final test report or expected artifact. A quiet screen or prompt
alone is inconclusive.

## 3. Send authorized input

Confirm the target is an idle shell with an empty prompt and the command
itself is authorized. Send literal text, inspect the pending line and recheck
the target. Submit only if the target and text still match.

```sh
tmux send-keys -t %33 -l -- 'pwd'
tmux capture-pane -p -t %33
tmux send-keys -t %33 Enter
```

Verify the result before sending anything else. Stop if the process changes
or the outcome is unclear.
