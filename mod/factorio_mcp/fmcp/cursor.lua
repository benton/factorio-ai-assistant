local args = require("fmcp.args")
local players = require("fmcp.players")
local design = require("fmcp.dry_run")
local library = require("fmcp.library")
local fail = require("fmcp.envelope").fail

local M = {}

function M.put_in_cursor(a)
  local p = players.get(a)
  local ref = design.library_ref(a)
  local s = not ref and args.string(a, "blueprint_string") or nil
  local cs = p.cursor_stack
  if not cs then fail("no_character", "player has no cursor") end
  if cs.valid_for_read then fail("cursor_busy", "cursor holds " .. cs.name) end
  if ref then
    local ok, e = pcall(library.copy_into, cs, ref.rec)
    if not ok then
      if cs.valid_for_read then cs.clear() end
      error(e, 0)
    end
  else
    local rc = cs.import_stack(s)
    if rc ~= 0 then
      cs.clear()
      fail("invalid_blueprint", "import_stack returned " .. string.format("%d", rc))
    end
  end
  local n = 0
  if cs.is_blueprint then n = cs.get_blueprint_entity_count() end
  return { entity_count = n, source = ref and ref.source or nil }
end

return M
