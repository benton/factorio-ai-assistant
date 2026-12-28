#!/bin/sh
# Start a local headless Factorio server for development (Mac Steam build).
# Usage: [SAVE=name] scripts/devserver.sh [create]   — SAVE is a zip under .dev/saves, default dev   — RCON on 127.0.0.1:27115, password "dev", game port 34297.
set -eu
cd "$(dirname "$0")/.."
D="$PWD/.dev"
SAVE="$D/saves/${SAVE:-dev}.zip"
F="${FACTORIO_BIN:-$HOME/Library/Application Support/Steam/steamapps/common/Factorio/factorio.app/Contents/MacOS/factorio}"
if [ "${1:-}" = create ] || [ ! -f "$SAVE" ]; then
  "$F" -c "$D/config.ini" --mod-directory "$D/mods" --create "$SAVE"
fi
tail -f /dev/null | "$F" -c "$D/config.ini" --mod-directory "$D/mods" --start-server "$SAVE" \
  --server-settings "$D/server-settings.json" --port 34297 \
  --rcon-bind 127.0.0.1:27115 --rcon-password dev
