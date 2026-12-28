local args = require("fmcp.args")
local players = require("fmcp.players")
local view = require("fmcp.view")

local M = {}

M.MAX_SIDE = 512

function M.find_entities(a)
  local p = players.get(a)
  local area = args.area(a, "area")
  local name = args.string(a, "name", true)
  local etype = args.string(a, "type", true)
  local limit = args.limit(a)
  view.check_area(area, M.MAX_SIDE)
  -- Only chunks the player's force has charted are searched, so the bot sees
  -- no more of the map than the player could.
  local list, truncated, uncharted = view.scan(p, area, { name = name, type = etype }, limit)
  local out = {}
  for i, e in ipairs(list) do
    local pos = e.position
    out[i] = { unit_number = e.unit_number, name = e.name, type = e.type,
               position = { x = pos.x, y = pos.y }, direction = e.direction }
  end
  return { entities = out, truncated = truncated, uncharted = uncharted }
end

return M
