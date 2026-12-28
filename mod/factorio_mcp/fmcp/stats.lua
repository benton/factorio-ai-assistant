-- get_stats: cumulative statistics of the player force on every surface, for
-- the Prometheus exporter (cmd/fmcp-exporter). Takes no arguments.
local summary = require("fmcp.summary")

local M = {}

-- Electric flow is joules per tick (docs/notes.md): x60 gives watts.
local WATTS = 60

local function sorted_keys(a, b)
  local seen, out = {}, {}
  for _, t in ipairs({ a or {}, b or {} }) do
    for k in pairs(t) do
      if not seen[k] then seen[k] = true; out[#out + 1] = k end
    end
  end
  table.sort(out)
  return out
end

local function qualities()
  local out = {}
  for name, q in pairs(prototypes.quality) do
    if not q.hidden then out[#out + 1] = name end
  end
  table.sort(out)
  return out
end

local function items(stats, quals)
  local rows = {}
  for _, name in ipairs(sorted_keys(stats.input_counts, stats.output_counts)) do
    for _, q in ipairs(quals) do
      local id = { name = name, quality = q }
      local made, used = stats.get_input_count(id), stats.get_output_count(id)
      if made ~= 0 or used ~= 0 then
        rows[#rows + 1] = { name = name, quality = q, produced = made, consumed = used }
      end
    end
  end
  return rows
end

-- pairs_of turns input/output counts into rows {[key]=name, [kin]=in, [kout]=out}.
local function pairs_of(stats, key, kin, kout)
  local rows = {}
  for _, name in ipairs(sorted_keys(stats.input_counts, stats.output_counts)) do
    local i, o = stats.input_counts[name] or 0, stats.output_counts[name] or 0
    if i ~= 0 or o ~= 0 then rows[#rows + 1] = { [key] = name, [kin] = i, [kout] = o } end
  end
  return rows
end

local function nonzero(t)
  local out = {}
  for k, v in pairs(t) do
    if v ~= 0 then out[k] = v end
  end
  return out
end

local function watts(stats, counts, category)
  local out = {}
  for name in pairs(counts) do
    local w = math.floor(summary.flow(stats, name, category, WATTS) + 0.5)
    if w ~= 0 then out[name] = w end
  end
  return out
end

-- charges sums accumulator energy and capacity per electric network on s.
local function charges(s, force)
  local energy, cap = {}, {}
  for _, a in pairs(s.find_entities_filtered{ type = "accumulator", force = force }) do
    local id = a.electric_network_id
    if id then
      energy[id] = (energy[id] or 0) + a.energy
      cap[id] = (cap[id] or 0) + a.electric_buffer_size
    end
  end
  return energy, cap
end

function M.get_stats()
  local force, enemy = game.forces.player, game.forces.enemy
  local quals = qualities()
  local surfaces, power = {}, {}
  for _, s in pairs(game.surfaces) do
    local row = { name = s.name, platform = s.platform ~= nil,
      items = items(force.get_item_production_statistics(s), quals),
      fluids = pairs_of(force.get_fluid_production_statistics(s), "name", "produced", "consumed"),
      pollution = pairs_of(s.pollution_statistics, "source", "emitted", "absorbed"),
      kills = nonzero(force.get_kill_count_statistics(s).input_counts),
      built = nonzero(force.get_entity_build_count_statistics(s).input_counts) }
    if row.platform then
      row.platform_name = s.platform.name
    elseif enemy then
      row.evolution = enemy.get_evolution_factor(s)
    end
    surfaces[#surfaces + 1] = row
    local energy, cap = charges(s, force)
    for _, n in ipairs(summary.networks(s, force)) do
      local row = { surface = s.name, network_id = n.id,
        production_w = watts(n.stats, n.stats.output_counts, "output"),
        consumption_w = watts(n.stats, n.stats.input_counts, "input") }
      if (cap[n.id] or 0) > 0 then row.accumulator_charge = energy[n.id] / cap[n.id] end
      power[#power + 1] = row
    end
  end
  table.sort(surfaces, function(x, y) return x.name < y.name end)
  table.sort(power, function(x, y) return x.network_id < y.network_id end)
  local researched = 0
  for _, t in pairs(force.technologies) do
    if t.researched then researched = researched + 1 end
  end
  local research = { progress = force.research_progress or 0, researched = researched }
  if force.current_research then research.current = force.current_research.name end
  return { tick = game.tick, players_online = #game.connected_players,
           rockets_launched = force.rockets_launched or 0, research = research,
           surfaces = surfaces, power = power }
end

return M
