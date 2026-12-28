-- Shared builders for list_trains / list_train_stops stubs.
local C = require("common")
local M = {}

M.FOREST = { index = 1 }

local function stop(o)
  local e = C.entity{ unit_number = o.unit_number, name = "train-stop", type = "train-stop", status = o.status,
    position = o.position, backer_name = o.name, trains_limit = o.limit or 4294967295, trains_count = o.count or 0,
    force = M.FOREST }
  e.get_train_stop_trains = function() return o.incoming or {} end
  e.get_stopped_train = function() return o.stopped end
  return e
end
M.stop = stop

-- train: o.stops is the schedule list (nil: get_records() returns nil), o.at the current stop.
function M.train(o)
  local sched = { current = o.current or 1, get_records = function()
    if o.records then return o.records end
  end }
  local t = { id = o.id, state = o.state, manual_mode = o.manual or false, speed = o.speed or 0,
    station = o.at, path_end_stop = o.dest, group = o.group or "",
    front_stock = { position = o.position or { x = 10, y = 20 } },
    locomotives = { front_movers = o.front or { {} }, back_movers = o.back or {} },
    cargo_wagons = o.cargo_wagons or {}, fluid_wagons = o.fluid_wagons or {},
    get_schedule = function() return sched end,
    get_contents = function() return o.contents or {} end,
    get_fluid_contents = function() return o.fluids or {} end }
  return t
end

-- world installs one player whose force and surface the train manager must be asked for.
function M.world(trains, stops, seen)
  local force = M.FOREST
  local surface = C.surface{}
  local p = C.player{ surface = surface, force = force }
  C.game({ p })
  game.train_manager = {
    get_trains = function(f)
      assert(f.surface == surface and f.force == force, "trains must be asked for the player's surface and force")
      return trains
    end,
    get_train_stops = function(f)
      assert(f.surface == surface and f.force == force, "stops must be asked for the player's surface and force")
      if seen then seen.station_name = f.station_name end
      local out = {}
      for _, s in ipairs(stops) do
        if f.station_name == nil or s.backer_name == f.station_name then out[#out + 1] = s end
      end
      return out
    end,
  }
end

return M
