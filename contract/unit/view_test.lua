local C = require("common")
local view = require("fmcp.view")

assert(view.item_key("iron-plate", "normal") == "iron-plate")
assert(view.item_key("iron-plate", "rare") == "iron-plate@rare")

assert(view.signal_key{ name = "iron-plate" } == "iron-plate")
assert(view.signal_key{ type = "item", name = "iron-plate", quality = "rare" } == "iron-plate@rare")
assert(view.signal_key{ type = "virtual", name = "signal-A" } == "virtual:signal-A")
assert(view.signal_key{ type = "fluid", name = "water" } == "fluid:water")
assert(view.signal_key{ type = "fluid", name = "water", quality = "rare" } == "fluid:water@rare")

local sigs = { { signal = { name = "a" }, count = 1 }, { signal = { name = "b" }, count = 2 },
               { signal = { name = "c" }, count = 3 } }
local m, trunc = view.signals(sigs, 2)
local n = 0
for _ in pairs(m) do n = n + 1 end
assert(n == 2 and trunc == true)
m, trunc = view.signals(nil, 2)
assert(next(m) == nil and trunc == false)

local counts, ct = view.item_counts({ { name = "x", quality = "normal", count = 2 },
  { name = "x", quality = "normal", count = 3 }, { name = "x", quality = "rare", count = 1 } }, 10)
assert(counts.x == 5 and counts["x@rare"] == 1 and ct == false)

assert(view.status_name{ status = 4 } == "item_ingredient_shortage")
assert(view.status_name{} == nil)
assert(view.train_state_name(7) == "wait_station" and view.train_state_name(nil) == nil)
local function names(list) local o = {} for i, c in ipairs(list) do o[i] = c.name .. "=" .. c.id end return table.concat(o, ",") end
assert(names(view.circuit_connectors("container")) == "circuit_red=1,circuit_green=2")
assert(names(view.circuit_connectors("electric-pole")) == "circuit_red=1,circuit_green=2")
for _, t in ipairs({ "arithmetic-combinator", "decider-combinator", "selector-combinator" }) do
  assert(names(view.circuit_connectors(t)) == "combinator_input_red=1,combinator_input_green=2,combinator_output_red=3,combinator_output_green=4")
end

assert(view.id_name("x") == "x")
assert(view.id_name({ name = "y" }) == "y")
assert(view.id_name(nil) == nil)

-- Chunk (0,0) and (1,0) charted, (2,0) not.
local force = C.force{ charted = function(cx, cy) return cy == 0 and cx <= 1 end }
local straddle = C.entity{ unit_number = 1, name = "big", position = { x = 31.9, y = 5 } }
local hidden = C.entity{ unit_number = 2, name = "far", position = { x = 70, y = 5 } }
local surface = C.surface{ entities = { straddle, hidden } }
local p = C.player{ surface = surface, force = force }

local area = { left_top = { x = 0, y = 0 }, right_bottom = { x = 96, y = 32 } }
local list, truncated, uncharted = view.scan(p, area, {}, 10)
assert(#list == 1 and list[1] == straddle and truncated == false and uncharted == true)
local cap_list, cap_trunc = view.scan(p, { left_top = { x = 0, y = 0 }, right_bottom = { x = 96, y = 32 } }, {}, 0)
assert(#cap_list == 0 and cap_trunc == true)

local e, code = view.resolve(p, { name = "nope", position = { x = 1, y = 1 } })
assert(e == nil and code == "not_found")
e, code = view.resolve(p, { name = "far", position = { x = 70, y = 5 } })
assert(e == nil and code == "not_visible")
e = view.resolve(p, { name = "big", position = { x = 31.9, y = 5 } })
assert(e == straddle)
assert(view.own(p, straddle))
assert(view.identity(straddle).unit_number == 1)
