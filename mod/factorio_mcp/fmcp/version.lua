-- get_version: the Factorio version, this bridge's version and whether Space Age is active.
-- Takes no arguments. The server adds its own version.
local M = {}

-- Matches info.json's "version" (a Go test keeps them equal). As a mod the
-- game reports the version itself; the soft-mod has no info.json, so it uses this.
M.BRIDGE_VERSION = "0.5.0"

function M.get_version()
  local mods = script.active_mods
  return {
    game = mods["base"] or "unknown",
    mod = mods["factorio-ai-assistant"] or M.BRIDGE_VERSION,
    space_age = mods["space-age"] ~= nil,
  }
end

return M
