-- Player lookup shared by every function that takes player_index.
local args = require("fmcp.args")
local fail = require("fmcp.envelope").fail
local view = require("fmcp.view")

local M = {}

function M.get(a)
  local idx = args.number(a, "player_index")
  local p = game.get_player(idx)
  if not (p and p.valid and p.connected) then
    fail("player_not_found", "no connected player " .. string.format("%d", idx))
  end
  return p
end

function M.character(p)
  local c = p.character
  if not (c and c.valid) then
    fail("no_character", "player " .. string.format("%d", p.index) .. " has no character")
  end
  return c
end

-- counts sums a LuaInventory's contents by item name; non-normal quality is keyed name@quality.
function M.counts(inv)
  return (view.item_counts(inv.get_contents()))
end

return M
