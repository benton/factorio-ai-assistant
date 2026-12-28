local C = require("common")
local I = require("inspect_common")

local RED = 1 -- circuit_red; also combinator_input_red, as in the real defines
local OUT_RED = 3 -- combinator_output_red

-- node builds an entity with LuaWireConnectors in e.conns, keyed by wire connector id.
local function node(o)
  local e = C.entity(o)
  e.conns = {}
  e.nets = o.nets or {}
  e.get_wire_connector = function(id, create)
    assert(create == false, "connectors must not be created")
    return e.conns[id]
  end
  e.get_circuit_network = function(id)
    assert(id ~= defines.wire_connector_id.pole_copper, "copper connector queried")
    return e.nets[id]
  end
  return e
end

local function conn(e, id)
  e.conns[id] = e.conns[id] or C.connector{ owner = e, id = id, wire_type = defines.wire_type.red }
  return e.conns[id]
end

local function wire(a, b, ida, idb)
  C.link(conn(a, ida), conn(b, idb or ida))
end

local function pole(n, x, y, o)
  o = o or {}
  o.unit_number, o.name, o.type, o.position = n, "small-electric-pole", "electric-pole", { x = x, y = y }
  return node(o)
end

local function combinator(n, x, y, nets)
  return node{ unit_number = n, name = "constant-combinator", type = "constant-combinator", position = { x = x, y = y }, nets = nets }
end

local function inserter(n, x, y)
  return node{ unit_number = n, name = "inserter", type = "inserter", position = { x = x, y = y } }
end

local function chain()
  local a = combinator(1, 2, 2, { [RED] = { network_id = 5, signals = {
    { signal = { type = "virtual", name = "signal-A" }, count = 3 } } } })
  local b, c = pole(2, 4, 2), inserter(3, 6, 2)
  wire(a, b, RED)
  wire(b, c, RED)
  -- A copper connection must never be followed, even if one shows up among the targets.
  local trap = pole(99, 8, 2)
  b.conns[RED].connections[#b.conns[RED].connections + 1] = {
    target = C.connector{ owner = trap, id = defines.wire_connector_id.pole_copper, wire_type = defines.wire_type.copper } }
  return { a, b, c }
end

local function triangle()
  local a, b, c = pole(1, 2, 2, { nets = { [RED] = { network_id = 8 } } }), pole(2, 4, 2), pole(3, 6, 2)
  wire(a, b, RED)
  wire(b, c, RED)
  wire(c, a, RED)
  return { a, b, c }
end

local function hidden(enemy)
  local a = combinator(1, 2, 2, { [RED] = { network_id = 5 } })
  local mid = pole(2, enemy and 4 or 40, 2, { enemy = enemy })
  local far = inserter(3, 6, 2)
  wire(a, mid, RED)
  wire(mid, far, RED)
  return { a, mid, far }
end

-- long builds an n-pole chain in the charted chunk.
local function long(n)
  local poles = {}
  for i = 0, n - 1 do
    poles[#poles + 1] = pole(i + 1, 0.5 + i % 30, 0.5 + math.floor(i / 30))
    if i > 0 then wire(poles[i], poles[i + 1], RED) end
  end
  poles[1].nets[RED] = { network_id = 6 }
  return poles
end

local function arithmetic(enemy)
  local c = node{ unit_number = 1, name = "arithmetic-combinator", type = "arithmetic-combinator",
    position = { x = 2, y = 2 }, enemy = enemy,
    nets = { [OUT_RED] = { network_id = 12, signals = { { signal = { name = "copper-plate" }, count = 5 } } },
             [RED] = { network_id = 11 } } }
  local ins, p = inserter(2, 6, 2), pole(3, 4, 2)
  wire(c, ins, OUT_RED, RED)
  wire(c, p, RED, RED) -- the combinator's input shares id 1 with circuit_red
  return { c, ins, p }
end

return {
  ok_chain = function() I.world(chain()) end,
  ok_loop = function() I.world(triangle()) end,
  ok_hidden_member = function() I.world(hidden(false)) end,
  ok_hidden_other_force = function() I.world(hidden(true)) end,
  ok_truncated = function() I.world(long(301)) end,
  ok_no_network = function()
    local a = combinator(1, 2, 2)
    conn(a, RED)
    I.world({ a })
  end,
  ok_combinator_output = function() I.world(arithmetic(false)) end,
  ok_combinator_input = function() I.world(arithmetic(false)) end,
  -- Live: get_wire_connector(id, false) is nil on a chest that was never wired.
  ok_unwired = function()
    I.world({ node{ unit_number = 1, name = "iron-chest", type = "container", position = { x = 2, y = 2 } } })
  end,
  bad_wire = function() I.world(chain()) end,
  bad_connector = function() I.world(chain()) end,
  missing_start = function() I.world(chain()) end,
  other_force = function() I.world(arithmetic(true)) end,
  not_visible_start = function() I.world({ combinator(1, 40, 2) }) end,
}
