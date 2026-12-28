#!/bin/sh
# Runs Claude Code in tmux session "bot" and lives as long as it does.
# Restarts resume the conversation (named factorio-bot); a new release starts a
# new one. Claude Code keeps the tool definitions a session first saw, so a
# resumed session would never see a release's changed tool descriptions or
# schemas. The release is stamped by the factorio-mcp binary's hash; the
# session id and stamp live in $HOME/.factorio-bot-session. BOT_SESSION_ID
# pins one conversation across releases instead (the old behaviour).
# The bot's instructions are appended to the system prompt on every start:
# a CLAUDE.md would not load, because file reads are denied to the bot.
# Claude Code shows a development-channels warning on every start. Unless
# BOT_CONFIRM_CHANNELS=0, confirm_channels answers it (see below). The only
# channel loaded is this image's own factorio-mcp server, so that is safe, and
# the exact-text match means a changed prompt is never blindly accepted.
# Attach:  docker exec -it factorio-claude tmux attach -t bot   (detach: Ctrl-b d)
set -eu
STATE="$HOME/.factorio-bot-session"
STAMP="$(sha256sum "$(command -v factorio-mcp)" | cut -c1-16)"
if [ -n "${BOT_SESSION_ID:-}" ]; then
  SID="$BOT_SESSION_ID"
else
  SID=""
  if [ -f "$STATE" ]; then
    read -r OLD_STAMP OLD_SID < "$STATE" || true
    [ "${OLD_STAMP:-}" = "$STAMP" ] && SID="${OLD_SID:-}"
  fi
  if [ -z "$SID" ]; then
    SID="$(cat /proc/sys/kernel/random/uuid)"
    printf '%s %s\n' "$STAMP" "$SID" > "$STATE.tmp" && mv "$STATE.tmp" "$STATE"
    echo "new release (factorio-mcp $STAMP): new conversation $SID" >&2
  fi
fi
NAME="${BOT_SESSION_NAME:-factorio-bot}"
PROMPT="$(cat /etc/factorio-bot/prompt.md)"

set -- claude --dangerously-load-development-channels server:factorio --append-system-prompt "$PROMPT"
if find "$HOME/.claude/projects" -name "$SID.jsonl" 2>/dev/null | grep -q .; then
  set -- "$@" --resume "$SID"
else
  set -- "$@" --session-id "$SID" --name "$NAME"
fi

# channel_prompt_ok <pane text>: true only for the known warning with choice 1 highlighted.
channel_prompt_ok() {
  printf '%s\n' "$1" | grep -q 'WARNING: Loading development channels' &&
    printf '%s\n' "$1" | grep -q 'Channels: server:factorio' &&
    printf '%s\n' "$1" | grep -Eq '(❯|>) *1\. I am using this for local development'
}

# confirm_channels: poll the pane for up to ~60 s, press Enter once on a match.
confirm_channels() {
  n=0
  while [ "$n" -lt 30 ]; do
    pane="$(tmux capture-pane -p -t bot 2>/dev/null || true)"
    if channel_prompt_ok "$pane"; then
      tmux send-keys -t bot Enter
      echo "confirmed the development-channels prompt" >&2
      return 0
    fi
    n=$((n + 1))
    sleep 2
  done
  echo "development-channels prompt not recognised after 60 s: attach and confirm if needed (prompt may have changed): docker exec -it factorio-claude tmux attach -t bot" >&2
}

tmux new-session -d -s bot -x 200 -y 50 "$@"
if [ "${BOT_CONFIRM_CHANNELS:-1}" != 0 ]; then
  confirm_channels &
fi
trap 'tmux kill-server 2>/dev/null; exit 0' TERM INT
while tmux has-session -t bot 2>/dev/null; do sleep 5 & wait $!; done
echo "claude exited; container stops so systemd restarts it" >&2
exit 1
