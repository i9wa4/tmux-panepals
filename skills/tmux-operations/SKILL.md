---
name: tmux-operations
license: MIT
description: |
  USE FOR: Inspect a running tmux pane, monitor a long command or send
  approved terminal input to a verified pane.
  DO NOT USE FOR: Agent messages, session startup or recovery.
---

# Operate a running tmux pane

## 1. Identify the target

Confirm the intended server socket, session, window and pane. Replace
`%17` below with the verified ID. On a named server, use the same
`-L name` or `-S /absolute/socket` after `tmux` throughout.

```sh
tmux list-sessions
tmux list-windows -a
tmux list-panes -a -F '#{socket_path} #{session_name}:#{window_index}.#{pane_index} #{pane_id} #{pane_current_command}'
tmux display-message -p -t %17 '#{socket_path} #{session_name} #{window_id} #{pane_id} #{pane_pid} #{pane_current_command} #{pane_in_mode}'
```

Recheck before reading or typing and after a change. Stop if the server,
ID or foreground process is unexpected or ambiguous. A matching title
or working directory cannot identify a replacement pane.

## 2. Monitor without input

Read up to 20 history lines plus the visible screen. Keep private terminal
output local.

```sh
tmux capture-pane -p -t %17 -S -20
```

For a long build, wait between checks and compare the latest output.
Confirm completion from the command's result or artifact. Silence, a
prompt or a process change alone cannot establish success. Leave a
chooser, approval prompt or busy process alone.

## 3. Send authorized terminal input

Use PanePals for agent messages. Never type into a pane to bypass
approval. For an authorized shell interaction, confirm an idle shell
with an empty input line and no active mode. Send literal text first.

```sh
tmux send-keys -t %17 -l 'pwd'
```

Check the target and pending text again. Submit only when authorized.

```sh
tmux send-keys -t %17 Enter
```

Read back the result. If delivery is uncertain, inspect before retrying.
Leave startup, restoration and session recovery to the human.
