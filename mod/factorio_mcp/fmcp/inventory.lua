local players = require("fmcp.players")

local M = {}

function M.get_inventory(a)
  local p = players.get(a)
  local c = players.character(p)
  local data = { items = players.counts(c.get_inventory(defines.inventory.character_main)) }
  local cs = p.cursor_stack
  if cs and cs.valid_for_read then
    data.cursor = { name = cs.name, count = cs.count }
  end
  return data
end

return M
