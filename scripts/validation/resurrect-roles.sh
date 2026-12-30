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
mkdir -p "$HOME/repo" "$HOME/other" "$XDG_CONFIG_HOME/panepals"
physical_home=$(cd -P "$HOME" && pwd -P)
IFS=/ read -ra home_parts <<<"${HOME#/}"
new_session=
for component in "${home_parts[@]}"; do
  new_session+=${new_session:+--}${component:0:1}
done
home_label=$new_session
new_session+=--repo
alias_label=$home_label--alias
# Exercise the published configuration verbatim, including tmux quoting.
sed -n '/^set -g @resurrect-hook-/p' "$2" >"$root/hooks.conf"
cd "$HOME/repo"
cat >"$XDG_CONFIG_HOME/panepals/panepals.md" <<'CONFIG'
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
  tmux set-option -g @resurrect-dir "$3"
  tmux set-option -g @resurrect-processes false
  tmux source-file "$root/hooks.conf"
}

view() {
  tmux list-panes -s -t "$new_session" -F '#{window_index}.#{pane_index}|#{@panepals_role}|#{pane_title}|#{pane_current_path}'
}

snapshot_last() {
  local directory target parent target_dir
  directory=$(cd -P "$1" && pwd -P) || return 1
  target=$(readlink "$directory/last") || return 1
  if [[ $target != /* ]]; then
    target="$directory/$target"
  fi
  parent=$(dirname "$target") || return 1
  target_dir=$(cd -P "$parent" && pwd -P) || return 1
  test "$target_dir" = "$directory" || return 1
  test -f "$target" || return 1
  test ! -L "$target" || return 1
  printf '%s/%s\n' "$target_dir" "${target##*/}"
}

old_snapshots="$root/old-snapshots"
new_snapshots="$root/new-snapshots"
mkdir "$old_snapshots" "$new_snapshots"

# Keep an exact old snapshot and its role trailer for rollback evidence.
# Resurrect names saves to the second. Keep the baseline out of the next save's directory.
start_server save repo "$old_snapshots"
tmux set-option -p -t repo:0.0 @panepals_role helper
"$plugin/scripts/save.sh" quiet
old_last=$(snapshot_last "$old_snapshots") || exit 1
cp -p "$old_last" "$root/old-resurrect-roles.txt"
grep -q '^#panepals-roles-v1' "$root/old-resurrect-roles.txt"
cp -p "$root/old-resurrect-roles.txt" "$root/old-pair-verification.txt"
tmux kill-server
wait "$server"

start_server save "$new_session" "$new_snapshots"
mkdir -p "$root/outside"
ln -s "$HOME/repo" "$HOME/alias"
ln -s "$root/outside" "$HOME/escape"
for dir in "$HOME/repo" "$HOME/alias"; do
  (
    cd "$dir"
    panepals launch-agents --dry-run test
  ) | jq -e '.plan.workspace == "~/repo"'
done
(
  cd "$HOME"
  panepals launch-agents --dry-run test
) | jq -e '.plan.workspace == "~"'
for dir in "$HOME/escape" "$root/outside"; do
  if (
    cd "$dir"
    panepals launch-agents --dry-run test
  ) >"$root/outside-attempt" 2>&1; then
    echo "accepted HOME-external path: $dir" >&2
    exit 1
  fi
  grep -Fq 'workspace root is outside canonical home' "$root/outside-attempt"
done
tmux split-window -d -t "$new_session:0" -c "$HOME"
tmux set-option -p -t "$new_session:0.0" @panepals_role helper
(
  cd -L "$HOME/alias"
  TMUX_PANE=$(tmux display-message -p -t "$new_session:0.0" '#{pane_id}') \
    panepals launch-agents test
)
tmux select-pane -t "$new_session:0.0" -T "manual title"
tmux select-pane -t "$new_session:0.1" -T "ordinary"
tmux select-pane -t "$new_session:1.0" -T "same title"
tmux select-pane -t "$new_session:1.1" -T "same title"
before=$(view)
printf '%s\n' "$before"
old=$(tmux list-panes -s -t "$new_session" -F '#{pane_id}')
"$plugin/scripts/save.sh" quiet
last=$(snapshot_last "$new_snapshots") || exit 1
grep -q '^#panepals-roles-v1' "$last"
tmux kill-server
wait "$server"

start_server restore bootstrap "$new_snapshots"
"$plugin/scripts/restore.sh"
view
test "$before" = "$(view)"
restored_old_last=$(snapshot_last "$old_snapshots") || exit 1
test "$restored_old_last" = "$old_last"
cmp -s "$old_last" "$root/old-resurrect-roles.txt"
cmp -s "$root/old-resurrect-roles.txt" "$root/old-pair-verification.txt"
grep -q '^#panepals-roles-v1' "$old_last"
restored_new_last=$(snapshot_last "$new_snapshots") || exit 1
test "$restored_new_last" = "$last"
grep -qF "$new_session" "$last"
if cmp -s "$root/old-resurrect-roles.txt" "$last"; then
  echo "old and new snapshot pairs must differ" >&2
  exit 1
fi
test "$old" != "$(tmux list-panes -s -t "$new_session" -F '#{pane_id}')"
test "$(tmux show-options -pqv -t "$new_session:0.0" @panepals_role)" = helper
test -z "$(tmux show-options -pqv -t "$new_session:0.1" @panepals_role)"
test "$(tmux show-options -pqv -t "$new_session:1.0" @panepals_role)" = worker
test "$(tmux show-options -pqv -t "$new_session:1.1" @panepals_role)" = peer
echo "Restored manual and launched roles, independent titles and an unassigned pane"

# A terminal stub stands in for the restored client.
tmux send-keys -t "$new_session:1.1" "exec awk '{ for (i=1; i<=8; i++) print \"Received message\", i; fflush() }'" Enter
worker=$(tmux display-message -p -t "$new_session:1.0" '#{pane_id}')
peer=$(tmux display-message -p -t "$new_session:1.1" '#{pane_id}')
(
  cd -L "$HOME/alias"
  TMUX_PANE="$worker" panepals send-heredoc --to peer <<<'restored delivery'
) >"$root/send"
cat "$root/send"
# send-heredoc omits the notification field on acceptance.
jq -e '.success and (has("notification") | not)' "$root/send"
tmux capture-pane -p -t "$peer" | grep -Fx 'Received message 8'
TMUX_PANE="$peer" panepals pop >"$root/claim"
archive=$(jq -er '.markdown_absolute_path' "$root/claim")
if [[ $archive != "$XDG_STATE_HOME/panepals/$alias_label"/agents/peer/read/* ]]; then
  echo "unexpected persisted workspace directory: $archive" >&2
  exit 1
fi
grep -q 'restored delivery' "$archive"
test ! -e "$XDG_STATE_HOME/panepals/$new_session"
echo "Delivered and claimed mail through one lexical alias directory"

# Retargeting an alias must not expose the directory bound to the old root.
rm "$HOME/alias"
ln -s "$HOME/other" "$HOME/alias"
other_worker=$(tmux new-window -dP -F '#{pane_id}' -t "$new_session:" -c "$HOME/other")
tmux set-option -p -t "$other_worker" @panepals_role worker
if (
  cd -L "$HOME/alias"
  TMUX_PANE="$other_worker" panepals pop
) >"$root/retargeted" 2>&1; then
  echo "retargeted alias accessed an unrelated mailbox" >&2
  exit 1
fi
grep -Fq 'workspace original root mismatch or invalid identity record' "$root/retargeted"

home_worker=$(tmux new-window -dP -F '#{pane_id}' -t "$new_session:" -c "$HOME")
tmux set-option -p -t "$home_worker" @panepals_role worker
(
  cd -L "$HOME"
  TMUX_PANE="$home_worker" panepals pop
) | jq -e '.success and .workspace == "~"'
test -d "$XDG_STATE_HOME/panepals/$home_label"

tmux set-option -pu -t "$new_session:0.0" @panepals_role
reject() {
  if panepals restore-roles "$1"; then
    echo "unexpectedly accepted $1" >&2
    exit 1
  fi
  test -z "$(tmux show-options -pqv -t "$new_session:0.0" @panepals_role)"
}
grep -v '^#panepals-roles-v1' "$last" >"$root/missing"
reject "$root/missing"
sed 's/manual title/stale title/' "$last" >"$root/stale"
reject "$root/stale"
reject "$root/old-resurrect-roles.txt"
# A valid new-name snapshot may still describe the wrong live working directory.
tmux respawn-pane -k -t "$new_session:0.0" -c "$HOME/other"
for _ in {1..50}; do
  if test "$(tmux display-message -p -t "$new_session:0.0" '#{pane_current_path}')" = "$physical_home/other"; then break; fi
  sleep 0.02
done
test "$(tmux display-message -p -t "$new_session:0.0" '#{pane_current_path}')" = "$physical_home/other"
reject "$last"
tmux respawn-pane -k -t "$new_session:0.0" -c "$HOME"
for _ in {1..50}; do
  if test "$(tmux display-message -p -t "$new_session:0.0" '#{pane_current_path}')" = "$physical_home"; then break; fi
  sleep 0.02
done
test "$(tmux display-message -p -t "$new_session:0.0" '#{pane_current_path}')" = "$physical_home"
tmux set-option -p -t "$new_session:1.1" @panepals_role other
reject "$last"
test "$(tmux show-options -pqv -t "$new_session:1.1" @panepals_role)" = other
tmux kill-pane -t "$new_session:1.1"
reject "$last"
echo "Rejected missing, mismatched, conflicting and incomplete restores"
