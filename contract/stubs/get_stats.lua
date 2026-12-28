local C = require("common")

-- qstats builds item statistics with per-quality counts: { name = { quality = n } }.
local function qstats(rin, rout)
  local function sums(t)
    local out = {}
    for name, qs in pairs(t) do
      out[name] = 0
      for _, n in pairs(qs) do out[name] = out[name] + n end
    end
    return out
  end
  local function count(t)
    return function(id) return (t[id.name] or {})[id.quality] or 0 end
  end
  return { input_counts = sums(rin), output_counts = sums(rout),
           get_input_count = count(rin), get_output_count = count(rout) }
end

local function counts(rin, rout) return { input_counts = rin, output_counts = rout } end

local function world(o)
  prototypes = { quality = {
    normal = { name = "normal" }, uncommon = { name = "uncommon" }, rare = { name = "rare" },
    ["quality-unknown"] = { name = "quality-unknown", hidden = true } } }
  local enemy = { get_evolution_factor = function(s) return o.evolution[s.name] end }
  game = { tick = o.tick, connected_players = o.players, surfaces = o.surfaces,
           forces = { player = o.force, enemy = enemy } }
end

return {
  ok = function()
    local nauvis = { name = "nauvis",
      pollution_statistics = counts({ boiler = 30 }, { tree = 12 }),
      find_entities_filtered = function(f)
        if f.type == "accumulator" then
          return { { electric_network_id = 7, energy = 2.5e6, electric_buffer_size = 5e6 } }
        end
        assert(f.type == "electric-pole")
        return {
          { electric_network_id = 7, electric_network_statistics = C.stats({ ["assembling-machine-1"] = 1500 }, { ["steam-engine"] = 2000 }) },
          { electric_network_id = 7, electric_network_statistics = C.stats({}, {}) },
        }
      end }
    local ship = { name = "platform-1", platform = { name = "Ship \"A\"" },
      pollution_statistics = counts({}, {}),
      find_entities_filtered = function() return {} end }
    local per = {
      nauvis = {
        items = qstats({ ["iron-plate"] = { normal = 60, rare = 2 }, ["copper-plate"] = { normal = 30 } },
                       { ["iron-plate"] = { normal = 20 } }),
        fluids = counts({ water = 1200 }, { water = 1000 }),
        kills = counts({ ["small-biter"] = 4 }, {}),
        built = counts({ ["stone-furnace"] = 10 }, {}),
      },
      ["platform-1"] = {
        items = qstats({ ["iron-plate"] = { normal = 5 } }, {}),
        fluids = counts({}, {}), kills = counts({}, {}), built = counts({}, {}),
      },
    }
    local force = { current_research = { name = "automation" }, research_progress = 0.5, rockets_launched = 1,
      technologies = { a = { researched = true }, b = { researched = true }, c = { researched = true }, d = { researched = false } },
      get_item_production_statistics = function(s) return per[s.name].items end,
      get_fluid_production_statistics = function(s) return per[s.name].fluids end,
      get_kill_count_statistics = function(s) return per[s.name].kills end,
      get_entity_build_count_statistics = function(s) return per[s.name].built end }
    world{ tick = 3600, players = { {}, {} }, force = force, evolution = { nauvis = 0.25 },
           surfaces = { nauvis = nauvis, ["platform-1"] = ship } }
  end,
  ok_idle = function()
    local empty = counts({}, {})
    local nauvis = { name = "nauvis", pollution_statistics = empty, find_entities_filtered = function() return {} end }
    local force = { research_progress = 0, rockets_launched = 0, technologies = {},
      get_item_production_statistics = function() return qstats({}, {}) end,
      get_fluid_production_statistics = function() return empty end,
      get_kill_count_statistics = function() return empty end,
      get_entity_build_count_statistics = function() return empty end }
    world{ tick = 60, players = {}, force = force, evolution = { nauvis = 0 }, surfaces = { nauvis = nauvis } }
  end,
}
