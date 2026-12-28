#!/bin/sh
# Starts the in-game bot in this terminal: Claude Code with only the Factorio
# tools. Settings come from bot/bot.env; stop it with /exit or Ctrl-C twice.
set -eu
cd "$(dirname "$0")"
HERE=$PWD
command -v claude >/dev/null || { echo "Claude Code (claude) is not installed or not on PATH" >&2; exit 1; }
[ -f bot/bot.env ] || { echo "Copy bot/bot.env.example to bot/bot.env and set FACTORIO_RCON_PASSWORD first" >&2; exit 1; }
# KEY=value lines, taken literally as docker's --env-file does, never run as shell code.
while IFS= read -r line || [ -n "$line" ]; do
  case $line in FACTORIO_*=*) export "${line%%=*}=${line#*=}" ;; esac
done < bot/bot.env
PATH="$HERE:$PATH"; export PATH
cd bot
# Players' chat drives this session, so it gets this folder's settings and the
# Factorio server only, not your own MCP servers, permissions or hooks. dontAsk
# refuses every tool that bot/.claude/settings.json does not allow, including
# ones Claude Code adds by itself, such as browser and computer control.
exec claude --strict-mcp-config --mcp-config .mcp.json --setting-sources project \
  --permission-mode dontAsk --no-chrome \
  --dangerously-load-development-channels server:factorio --append-system-prompt "$(cat bot-prompt.md)"
