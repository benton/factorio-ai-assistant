local I = require("inspect_common")
local C = require("common")

local function all() return true end

local function pole(n, net, x, y, rin, rout)
  return I.entity{ unit_number = n, name = "small-electric-pole", type = "electric-pole", position = { x = x, y = y },
    electric_network_id = net, electric_network_statistics = C.stats(rin or {}, rout or {}) }
end

-- Network 2 first and network 1's second pole carrying other statistics: the mod
-- sorts by id and reads each network's statistics from its first pole.
local function two()
  return {
    pole(3, 2, 40, 40, {}, { ["solar-panel"] = 500 }),
    pole(1, 1, 1, 1, { ["assembling-machine-1"] = 1500 }, { ["steam-engine"] = 2000 }),
    pole(2, 1, 10, 1, { ["assembling-machine-1"] = 9999 }, {}),
    pole(4, nil, 12, 12), -- not on any network
  }
end

return {
  ok_two_networks = function() I.world(two(), nil, all) end,
  ok_uncharted = function()
    I.world({ pole(1, 1, 1, 1, {}, { ["steam-engine"] = 100 }), pole(2, 2, 40, 2) })
  end,
  ok_many_poles = function()
    local list = {}
    for i = 1, 7 do list[i] = pole(i, 1, 2 * i, 1) end
    I.world(list, nil, all)
  end,
  ok_truncated = function()
    local list = {}
    for i = 1, 101 do list[i] = pole(i, i, 0.5 + (i - 1) % 10 * 2, 0.5 + math.floor((i - 1) / 10) * 2) end
    I.world(list, nil, all)
  end,
  area_too_large = function() I.world({}) end,
}
