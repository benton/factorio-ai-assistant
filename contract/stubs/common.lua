-- Stub builders for Factorio runtime objects. Methods use Factorio's dot-call style.
local C = {}

function C.inventory(contents)
  return { get_contents = function()
    local out = {}
    for n, c in pairs(contents) do out[#out + 1] = { name = n, count = c, quality = "normal" } end
    return out
  end }
end

function C.cursor(item)
  local cs = { valid_for_read = item ~= nil }
  if item then cs.name, cs.count = item.name, item.count end
  cs.clear = function() cs.valid_for_read = false end
  return cs
end

-- player builds a connected player; o.no_character drops the character.
function C.player(o)
  o = o or {}
  local p = { valid = true, connected = true, index = o.index or 1, surface = o.surface,
              force = o.force or {}, cursor_stack = o.cursor_stack or C.cursor(nil),
              controller_type = o.controller_type or defines.controllers.character }
  if not o.no_character then
    local inv = C.inventory(o.items or {})
    p.character = { valid = true, get_inventory = o.get_inventory or function(i)
      assert(i == defines.inventory.character_main)
      return inv
    end }
  end
  return p
end

-- stack_importing gives a script inventory stack whose import_stack accepts
-- the strings in known (string -> entity list) as blueprints and refuses others.
function C.stack_importing(known, stack)
  stack = stack or {}
  stack.import_stack = function(s)
    stack.imported = s
    local ents = known[s]
    if not ents then return 1 end
    stack.valid_for_read, stack.is_blueprint = true, true
    stack.get_blueprint_entities = function() return ents end
    stack.get_blueprint_entity_count = function() return #ents end
    return 0
  end
  return stack
end

function C.game(players, surfaces, blueprints)
  game = { get_player = function(i) return players[i] end, surfaces = surfaces or {},
           blueprints = blueprints or {} }
end

-- record builds a LuaRecord with Factorio's field names. o.type is the raw type
-- ("blueprint", "blueprint-book", "deconstruction-planner", "upgrade-planner").
function C.record(o)
  local ents = o.entities or {}
  return {
    valid = true, type = o.type or "blueprint", label = o.label,
    blueprint_description = o.description, planner_description = o.description,
    is_preview = o.preview or false, contents = o.contents,
    blueprint_snap_to_grid = o.snap, blueprint_absolute_snapping = o.absolute or false,
    cost_to_build = o.cost,
    export_record = function() return o.export or "" end,
    get_blueprint_entities = function() if #ents > 0 then return ents end end,
    get_blueprint_tiles = function() return o.tiles end,
    get_blueprint_entity_count = function() return o.count or #ents end, -- o.count fakes a huge record
  }
end

-- stats builds a LuaFlowStatistics whose one-minute flow equals the given rates.
function C.stats(rin, rout)
  return { input_counts = rin, output_counts = rout, get_flow_count = function(o)
    assert(o.precision_index == defines.flow_precision_index.one_minute)
    local t = o.category == "input" and rin or rout
    return t[o.name] or 0
  end }
end

-- force builds a LuaForce; o.charted(cx, cy) says which chunks are charted.
function C.force(o)
  o = o or {}
  return { index = o.index or 1, is_chunk_charted = function(_, c)
    return o.charted == nil or o.charted(c.x, c.y)
  end }
end

local function inside(pos, a)
  return pos.x >= a[1].x and pos.x < a[2].x and pos.y >= a[1].y and pos.y < a[2].y
end

-- surface builds a LuaSurface over o.entities (made by C.entity); the entities
-- get their surface field set.
function C.surface(o)
  o = o or {}
  local s = { index = o.index or 1, name = o.name or "nauvis", entities = o.entities or {} }
  for _, e in ipairs(s.entities) do e.surface = s end
  function s.find_entities_filtered(f)
    local out = {}
    for _, e in ipairs(s.entities) do
      if (not f.area or inside(e.position, f.area)) and (not f.name or f.name == e.name)
        and (not f.type or f.type == e.type) and (not f.force or f.force == e.force) then
        out[#out + 1] = e
      end
      if f.limit and #out >= f.limit then break end
    end
    return out
  end
  function s.find_entity(name, pos)
    for _, e in ipairs(s.entities) do
      if e.name == name and e.position.x == pos.x and e.position.y == pos.y then return e end
    end
  end
  return s
end

-- connector builds a LuaWireConnector; link two of them with C.link.
function C.connector(o)
  return { owner = o.owner, wire_connector_id = o.id, wire_type = o.wire_type, connections = {} }
end

-- link wires a to b both ways.
function C.link(a, b)
  a.connections[#a.connections + 1] = { target = b, origin = 1 }
  b.connections[#b.connections + 1] = { target = a, origin = 1 }
end

-- entity builds a LuaEntity: every option field is copied across, so methods
-- are passed as closures. Defaults make it valid with a force of index 1.
function C.entity(o)
  local e = { valid = true, force = { index = 1 }, direction = 0 }
  for k, v in pairs(o) do e[k] = v end
  e.type = e.type or e.name
  return e
end

return C
