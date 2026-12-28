-- list_electric_networks: group the force's power poles in an area by electric network.
local args = require("fmcp.args")
local players = require("fmcp.players")
local summary = require("fmcp.summary")
local view = require("fmcp.view")

local M = {}

M.MAX_SIDE = 512
M.SCAN_CAP = 5000
M.MAX_NETWORKS = 100
M.EXAMPLES = 5

function M.list_electric_networks(a)
  local p = players.get(a)
  local area = args.area(a, "area")
  view.check_area(area, M.MAX_SIDE)
  local poles, truncated, uncharted = view.scan(p, area, { type = "electric-pole", force = p.force }, M.SCAN_CAP)
  local groups, ids = {}, {}
  for _, pole in ipairs(poles) do
    local id = pole.electric_network_id
    if id ~= nil then
      local g = groups[id]
      if g == nil then
        g = { id = id, stats = pole.electric_network_statistics, poles = 0, examples = {}, bounds = nil }
        groups[id] = g
        ids[#ids + 1] = id
      end
      local pos = pole.position
      g.poles = g.poles + 1
      if #g.examples < M.EXAMPLES then g.examples[#g.examples + 1] = view.identity(pole) end
      local b = g.bounds
      if b == nil then
        g.bounds = { left_top = { x = pos.x, y = pos.y }, right_bottom = { x = pos.x, y = pos.y } }
      else
        b.left_top.x = math.min(b.left_top.x, pos.x)
        b.left_top.y = math.min(b.left_top.y, pos.y)
        b.right_bottom.x = math.max(b.right_bottom.x, pos.x)
        b.right_bottom.y = math.max(b.right_bottom.y, pos.y)
      end
    end
  end
  table.sort(ids)
  local out = {}
  for _, id in ipairs(ids) do
    if #out >= M.MAX_NETWORKS then
      truncated = true
      break
    end
    local g = groups[id]
    local prod, cons = summary.network_power(g.stats)
    out[#out + 1] = { network_id = id, poles = g.poles, bounds = g.bounds, examples = g.examples,
      production_kw = prod, consumption_kw = cons }
  end
  return { networks = out, truncated = truncated, uncharted = uncharted }
end

return M
