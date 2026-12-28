local T = require("train_common")

local function stops()
  return {
    T.stop{ unit_number = 22, name = "Iron Drop", position = { x = 5, y = 5 }, status = 1, count = 1,
      incoming = { { id = 7 }, { id = 1 } }, stopped = { id = 1 } },
    T.stop{ unit_number = 21, name = "Copper Drop", position = { x = 9, y = 5 }, status = 6, limit = 1 },
    T.stop{ unit_number = 20, name = "Iron Drop", position = { x = 1, y = 5 }, status = 1, limit = 0 },
  }
end

local function many(n)
  local list = {}
  for i = 1, n do
    list[i] = T.stop{ unit_number = i, name = string.format("Stop %03d", i), position = { x = i, y = 5 }, status = 1 }
  end
  return list
end

local function crowded()
  local ids = {}
  for i = 25, 1, -1 do ids[#ids + 1] = { id = i } end
  return { T.stop{ unit_number = 1, name = "Hub", position = { x = 5, y = 5 }, status = 1, count = 25, incoming = ids } }
end

return {
  ok_default_limit = function() T.world({}, many(51)) end,
  ok_incoming_capped = function() T.world({}, crowded()) end,
  ok_stops = function() T.world({}, stops()) end,
  ok_name_filter = function()
    T.world({}, stops())
    -- the fixture request names "Iron Drop"; fail loudly if the mod did not pass it through
    local real = game.train_manager.get_train_stops
    game.train_manager.get_train_stops = function(f)
      local out = real(f)
      assert(f.station_name == "Iron Drop", "station_name not passed to the train manager")
      return out
    end
  end,
  ok_limit = function() T.world({}, stops()) end,
  ok_none = function() T.world({}, {}) end,
  bad_limit = function() T.world({}, stops()) end,
}
