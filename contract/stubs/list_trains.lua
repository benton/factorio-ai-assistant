local T = require("train_common")

local iron_drop = T.stop{ unit_number = 10, name = "Iron Drop", position = { x = 5, y = 5 } }

-- Unsorted on purpose: the mod orders by id.
local function trains()
  return {
    T.train{ id = 3, state = defines.train_state.manual_control, manual = true, speed = 0 },
    T.train{ id = 2, state = defines.train_state.no_path, dest = { valid = true, backer_name = "Copper Drop" },
      group = "copper", records = { { station = "Copper Pickup" }, { station = "Copper Drop" } }, current = 2,
      cargo_wagons = { {} } },
    T.train{ id = 1, state = defines.train_state.wait_station, at = iron_drop,
      records = { { station = "Iron Pickup" }, { station = "Iron Drop" }, { rail = {} } }, current = 2,
      cargo_wagons = { {}, {} }, speed = 0,
      contents = { { name = "iron-ore", quality = "normal", count = 3000 },
                   { name = "iron-ore", quality = "normal", count = 1000 },
                   { name = "copper-plate", quality = "rare", count = 5 } },
      fluids = { water = 250.5 } },
  }
end
local function with(list) T.world(list(), {}) end

local function many(n)
  local list = {}
  for i = 1, n do list[i] = T.train{ id = i, state = defines.train_state.no_schedule } end
  return list
end

local function long_schedule()
  local records = {}
  for i = 1, 51 do records[i] = { station = "Stop " .. i } end
  return { T.train{ id = 1, state = defines.train_state.on_the_path, records = records, current = 51 } }
end

return {
  ok_default_limit = function() T.world(many(21), {}) end,
  ok_schedule_truncated = function() T.world(long_schedule(), {}) end,
  ok_all = function() with(trains) end,
  ok_station_filter = function() with(trains) end,
  ok_state_filter = function() with(trains) end,
  ok_manual_no_schedule = function() with(trains) end,
  ok_no_trains = function() T.world({}, {}) end,
  ok_limit = function() with(trains) end,
  bad_state = function() with(trains) end,
  bad_limit = function() with(trains) end,
  player_not_found = function() require("common").game({}) end,
}
