#!/usr/bin/env bash
# Claude Code status line that also feeds agent-manager's Claude stats
# (model, effort, context use, cost, 5h/7d plan limits and their resets).
#
# Claude Code hands these numbers only to its status-line command, so this
# script keeps a copy of each session's JSON in
#   ${CLAUDE_STATS_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/claude-stats}/<session_id>.json
# which agent-manager reads by the conversation id it stores per session.
#
# Install: copy to ~/.claude/statusline.sh, chmod +x, and in
# ~/.claude/settings.json set
#   "statusLine": { "type": "command", "command": "~/.claude/statusline.sh" }
# Needs jq. Readings refresh after each Claude response.
input=$(cat)

j() { echo "$input" | jq -r "$1 // empty" 2>/dev/null; }

stats_dir="${CLAUDE_STATS_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/claude-stats}"
sid=$(j '.session_id' | tr -cd 'A-Za-z0-9_-')
if [ -n "$sid" ] && mkdir -p "$stats_dir" 2>/dev/null; then
  tmp="$stats_dir/.$sid.$$"
  printf '%s' "$input" > "$tmp" && mv -f "$tmp" "$stats_dir/$sid.json"
  [ $(( RANDOM % 50 )) -eq 0 ] && find "$stats_dir" -maxdepth 1 -name '*.json' -mtime +8 -delete 2>/dev/null
fi

# The line Claude Code shows under its prompt.
model=$(j '.model.display_name')
ctx=$(j '.context_window.used_percentage')
out="${model:-?}"
[ -n "$ctx" ] && out+=" | ctx ${ctx%.*}%"
printf '%s\n' "$out"
