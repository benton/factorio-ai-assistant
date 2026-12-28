local args = require("fmcp.args")
local players = require("fmcp.players")
local fail = require("fmcp.envelope").fail

local M = {}

-- Scales from LuaFlowStatistics.get_flow_count (one_minute precision) to the
-- contract units. Calibrated against a live 2.1 server; see docs/notes.md.
M.ITEM_PER_MIN = 1
M.ELECTRIC_KW = 60 / 1000 -- flow is joules per tick

function M.flow(stats, name, category, scale)
  return stats.get_flow_count{ name = name, category = category,
    precision_index = defines.flow_precision_index.one_minute, count = false } * scale
end
local flow = M.flow

-- networks lists the electric networks with a pole of force on surface as
-- {id, stats}, sorted by id.
function M.networks(surface, force)
  local seen, out = {}, {}
  for _, pole in pairs(surface.find_entities_filtered{ type = "electric-pole", force = force }) do
    local id = pole.electric_network_id
    if id and not seen[id] then
      seen[id] = true
      out[#out + 1] = { id = id, stats = pole.electric_network_statistics }
    end
  end
  table.sort(out, function(x, y) return x.id < y.id end)
  return out
end

local function round(x) return math.floor(x * 100 + 0.5) / 100 end

-- network_power returns an electric network's production and consumption in kW,
-- rounded to two places.
function M.network_power(stats)
  local prod, cons = 0, 0
  for name in pairs(stats.output_counts) do prod = prod + flow(stats, name, "output", M.ELECTRIC_KW) end
  for name in pairs(stats.input_counts) do cons = cons + flow(stats, name, "input", M.ELECTRIC_KW) end
  return round(prod), round(cons)
end

local function power(surface, force)
  local out = {}
  for _, n in ipairs(M.networks(surface, force)) do
    local prod, cons = M.network_power(n.stats)
    out[#out + 1] = { network_id = n.id, production_kw = prod, consumption_kw = cons }
  end
  return out
end

local function production(surface, force, top)
  local stats = force.get_item_production_statistics(surface)
  local rows, names = {}, {}
  for name in pairs(stats.input_counts) do names[name] = true end
  for name in pairs(stats.output_counts) do names[name] = true end
  for name in pairs(names) do
    local made = round(flow(stats, name, "input", M.ITEM_PER_MIN))
    local used = round(flow(stats, name, "output", M.ITEM_PER_MIN))
    if made > 0 or used > 0 then
      rows[#rows + 1] = { name = name, produced_per_min = made, consumed_per_min = used }
    end
  end
  table.sort(rows, function(x, y)
    if x.produced_per_min ~= y.produced_per_min then return x.produced_per_min > y.produced_per_min end
    return x.name < y.name
  end)
  local out = {}
  for i = 1, math.min(top, #rows) do out[i] = rows[i] end
  return out
end

function M.get_summary(a)
  local p = players.get(a)
  local surface = p.surface
  local sname = args.string(a, "surface", true)
  if sname then
    surface = game.surfaces[sname]
    if not surface then fail("bad_request", "unknown surface " .. sname) end
  end
  local top = math.floor(args.number(a, "top", 20))
  local force = p.force
  local research = { progress = force.research_progress or 0, queue = {} }
  if force.current_research then research.current = force.current_research.name end
  for i, t in ipairs(force.research_queue or {}) do research.queue[i] = t.name end
  return { surface = surface.name, research = research,
           power = power(surface, force), production = production(surface, force, top) }
end

return M
