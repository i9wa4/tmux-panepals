#!/usr/bin/env bash
# Run only against two new, private servers. No user config or model clients.
set -euo pipefail
unset TMUX TMUX_PANE PANEPALS_CONFIG
plugin=$1
root=$(mktemp -d /tmp/panepals-roles.XXXXXXXX)
cleanup() {
  tmux -S "$root/save" kill-server 2>/dev/null || true
  tmux -S "$root/restore" kill-server 2>/dev/null || true
  rm -rf "$root"
}
trap cleanup EXIT
export HOME="$root/home" XDG_STATE_HOME="$root/home/state" XDG_CONFIG_HOME="$root/home/config"
export SHELL TERM=xterm-256color
SHELL=$(command -v bash)
mkdir -p "$HOME/repo"
# Exercise the published configuration verbatim, including tmux quoting.
sed -n '/^set -g @resurrect-hook-/p' "$2" >"$root/hooks.conf"
cd "$HOME/repo"
cat >"$HOME/team.md" <<'CONFIG'
---
presets:
  test:
    columns:
      - panes:
          - role: worker
            command: sleep 90
          - role: peer
            command: sleep 90
---
## `edges`
```mermaid
graph LR
worker --- peer
```
CONFIG

start_server() {
  unset TMUX TMUX_PANE
  tmux -S "$root/$1" -f /dev/null -D &
  server=$!
  for _ in {1..100}; do
    if tmux -S "$root/$1" show-options -g >/dev/null 2>&1; then break; fi
    sleep 0.02
  done
  tmux -S "$root/$1" new-session -d -s "$2" -c "$HOME" -x 140 -y 48
  TMUX=$(tmux -S "$root/$1" display-message -p '#{socket_path},#{pid},0')
  export TMUX
  tmux set-option -g @resurrect-dir "$root/snapshots"
  tmux set-option -g @resurrect-processes false
  tmux source-file "$root/hooks.conf"
}

view() {
  tmux list-panes -s -t team -F '#{window_index}.#{pane_index}|#{@panepals_role}|#{pane_title}'
}

start_server save team
tmux split-window -d -t team:0 -c "$HOME"
tmux set-option -p -t team:0.0 @panepals_role helper
TMUX_PANE=$(tmux display-message -p -t team:0.0 '#{pane_id}') \
  panepals launch-agents test --config "$HOME/team.md"
tmux select-pane -t team:0.0 -T "manual title"
tmux select-pane -t team:0.1 -T "ordinary"
tmux select-pane -t team:1.0 -T "same title"
tmux select-pane -t team:1.1 -T "same title"
before=$(view)
printf '%s\n' "$before"
old=$(tmux list-panes -s -t team -F '#{pane_id}')
"$plugin/scripts/save.sh" quiet
last="$root/snapshots/last"
grep -q '^#panepals-roles-v1' "$last"
tmux kill-server
wait "$server"

start_server restore bootstrap
"$plugin/scripts/restore.sh"
view
test "$before" = "$(view)"
test "$old" != "$(tmux list-panes -s -t team -F '#{pane_id}')"
test "$(tmux show-options -pqv -t team:0.0 @panepals_role)" = helper
test -z "$(tmux show-options -pqv -t team:0.1 @panepals_role)"
test "$(tmux show-options -pqv -t team:1.0 @panepals_role)" = worker
test "$(tmux show-options -pqv -t team:1.1 @panepals_role)" = peer
echo "Restored manual and launched roles, independent titles and an unassigned pane"

# A terminal stub stands in for the restored client.
tmux send-keys -t team:1.1 "exec awk '{ for (i=1; i<=8; i++) print \"Received message\", i; fflush() }'" Enter
worker=$(tmux display-message -p -t team:1.0 '#{pane_id}')
peer=$(tmux display-message -p -t team:1.1 '#{pane_id}')
TMUX_PANE="$worker" panepals send-heredoc --config "$HOME/team.md" --to peer <<<'restored delivery' >"$root/send"
cat "$root/send"
# send-heredoc omits the notification field on acceptance.
jq -e '.success and (has("notification") | not)' "$root/send"
tmux capture-pane -p -t "$peer" | grep -Fx 'Received message 8'
TMUX_PANE="$peer" panepals pop --config "$HOME/team.md" >"$root/claim"
grep -q 'restored delivery' "$(jq -er '.markdown_absolute_path' "$root/claim")"
echo "Delivered and claimed mail using restored roles"

tmux set-option -pu -t team:0.0 @panepals_role
reject() {
  if panepals restore-roles "$1"; then
    echo "unexpectedly accepted $1" >&2
    exit 1
  fi
  test -z "$(tmux show-options -pqv -t team:0.0 @panepals_role)"
}
grep -v '^#panepals-roles-v1' "$last" >"$root/missing"
reject "$root/missing"
sed 's/manual title/stale title/' "$last" >"$root/stale"
reject "$root/stale"
tmux set-option -p -t team:1.1 @panepals_role other
reject "$last"
test "$(tmux show-options -pqv -t team:1.1 @panepals_role)" = other
tmux kill-pane -t team:1.1
reject "$last"
echo "Rejected missing, mismatched, conflicting and incomplete restores"
