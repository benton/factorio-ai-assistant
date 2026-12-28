-- Ghost placement (v2): place_blueprint builds a design as ghosts for the
-- player's construction bots; clear_placement removes the unbuilt ones.
local args = require("fmcp.args")
local players = require("fmcp.players")
local design = require("fmcp.dry_run")
local library = require("fmcp.library")
local fail = require("fmcp.envelope").fail

local M = {}

M.MAX_ENTITIES = design.MAX_ENTITIES
M.MAX_PLACEMENTS = 100

-- check_allowed admits admins and players named in the server's allow list.
function M.check_allowed(p, a, what)
  what = what or "place blueprints"
  local allow = a.allow or {}
  if type(allow) ~= "table" then fail("bad_request", "allow must be a list") end
  if p.admin then return end
  for _, name in ipairs(allow) do
    if name == p.name then return end
  end
  fail("not_allowed", "player " .. p.name .. " may not " .. what)
end
local check_allowed = M.check_allowed

-- rotate turns an entity clockwise about the origin by a cardinal direction.
local function rotate(e, dir)
  local x, y = e.position.x, e.position.y
  for _ = 1, dir / 4 do
    local nx = -y -- no "x, y = -y, x": gopher-lua (the test VM) assigns it left to right
    y = x
    x = nx
  end
  return { name = e.name, position = { x = x, y = y }, direction = (e.direction + dir) % 16 }
end


-- ghost_kind returns "entity" or "tile" for a ghost that is still unbuilt, else nil.
local function ghost_kind(g)
  if not g.valid then return nil end
  if g.type == "entity-ghost" then return "entity" end
  if g.type == "tile-ghost" then return "tile" end
end

-- count_ghosts counts a build's unbuilt entity and tile ghosts.
local function count_ghosts(ghosts)
  local n = { entity = 0, tile = 0 }
  for _, g in pairs(ghosts) do
    local k = ghost_kind(g)
    if k then n[k] = n[k] + 1 end
  end
  return n.entity, n.tile
end

-- prune drops placements with no unbuilt ghosts left, then the oldest beyond MAX_PLACEMENTS.
local function prune(placements)
  local ids = {}
  for id, pl in pairs(placements) do
    local live = false
    for _, g in pairs(pl.ghosts) do
      if ghost_kind(g) then live = true break end
    end
    if live then ids[#ids + 1] = id else placements[id] = nil end
  end
  table.sort(ids)
  for i = 1, #ids - M.MAX_PLACEMENTS + 1 do placements[ids[i]] = nil end
end

local function key(name, x, y) return name .. "@" .. x .. "," .. y end

-- record_placement stores the ghosts for clear_placement and returns the new id.
local function record_placement(p, ghosts)
  storage.fmcp_placements = storage.fmcp_placements or {}
  prune(storage.fmcp_placements)
  storage.fmcp_next_placement_id = (storage.fmcp_next_placement_id or 0) + 1
  local id = storage.fmcp_next_placement_id
  storage.fmcp_placements[id] = { player_index = p.index, ghosts = ghosts }
  return id
end

-- build_blueprint turns a design about the centre of the build tile; designs
-- (rotate above) turn about its corner. TURN_SHIFT, by direction, moves the build
-- tile so both agree (measured live on 2.1: East lands one tile too far east, South
-- one too far south-east, West one too far south). The integration test reads this line.
M.TURN_SHIFT = { [0] = { 0, 0 }, [4] = { -1, 0 }, [8] = { -1, -1 }, [12] = { 0, -1 } }

-- place_library builds a library blueprint by reference. Its stack uses absolute
-- 1x1 snapping like designs, so blueprint position (0,0) lands at floor(origin).
function M.place_library(p, ref, origin, dir)
  local shift = M.TURN_SHIFT[dir]
  local ox, oy = math.floor(origin.x) + shift[1], math.floor(origin.y) + shift[2]
  local inv = game.create_inventory(1)
  local ok, ghosts = pcall(function()
    local st = inv[1]
    library.copy_into(st, ref.rec)
    st.blueprint_snap_to_grid = { 1, 1 }
    st.blueprint_absolute_snapping = true
    return st.build_blueprint{ surface = p.surface, force = p.force, position = { x = ox, y = oy },
      direction = dir, build_mode = defines.build_mode.forced, by_player = p }
  end)
  inv.destroy()
  if not ok then error(ghosts, 0) end

  local short = {}
  for _, e in ipairs(ref.rec.get_blueprint_entities() or {}) do short[e.name] = (short[e.name] or 0) + 1 end
  for _, g in pairs(ghosts) do
    if ghost_kind(g) == "entity" and short[g.ghost_name] then short[g.ghost_name] = short[g.ghost_name] - 1 end
  end
  local names, skipped = {}, {}
  for name, n in pairs(short) do
    if n > 0 then names[#names + 1] = name end
  end
  table.sort(names)
  for _, name in ipairs(names) do skipped[#skipped + 1] = { name = name, count = short[name] } end
  local n, tiles = count_ghosts(ghosts)
  return { placement_id = record_placement(p, ghosts), ghost_count = n,
           tile_ghost_count = tiles > 0 and tiles or nil, skipped = skipped, source = ref.source }
end

function M.place_blueprint(a)
  local p = players.get(a)
  check_allowed(p, a)
  local origin = args.position(a.origin, "origin")
  local dir = args.number(a, "direction", 0)
  if dir ~= 0 and dir ~= 4 and dir ~= 8 and dir ~= 12 then
    fail("bad_request", "direction must be 0, 4, 8 or 12")
  end
  local ref = design.blueprint_ref(a, M.MAX_ENTITIES)
  if ref then return M.place_library(p, ref, origin, dir) end
  local list = design.entities(a)
  if #list == 0 then fail("bad_request", "entities is empty") end
  if #list > M.MAX_ENTITIES then fail("bad_request", "more than " .. M.MAX_ENTITIES .. " entities") end

  -- With absolute 1x1 snapping a ghost lands at floor(position) + its blueprint
  -- position (measured live on 2.1), so building at floor(origin) puts each entity at origin + position.
  local ox, oy = math.floor(origin.x), math.floor(origin.y)
  local ents = {}
  for i, e in ipairs(list) do
    if not prototypes.entity[e.name] then fail("bad_request", "unknown entity " .. e.name) end
    local r = rotate(e, dir)
    ents[i] = { entity_number = i, name = r.name, position = r.position, direction = r.direction }
  end

  local inv = game.create_inventory(1)
  local ok, ghosts = pcall(function()
    local st = inv[1]
    st.set_stack{ name = "blueprint" }
    st.set_blueprint_entities(ents)
    st.blueprint_snap_to_grid = { 1, 1 }
    st.blueprint_absolute_snapping = true
    -- forced = shift-placement: colliding entities are skipped instead of failing the whole design.
    return st.build_blueprint{ surface = p.surface, force = p.force, position = { x = ox, y = oy },
      build_mode = defines.build_mode.forced, by_player = p }
  end)
  inv.destroy()
  if not ok then error(ghosts, 0) end

  local placed = {}
  for _, g in pairs(ghosts) do
    if ghost_kind(g) == "entity" then placed[key(g.ghost_name, g.position.x, g.position.y)] = true end
  end
  local skipped = {}
  for i, e in ipairs(ents) do
    if not placed[key(e.name, ox + e.position.x, oy + e.position.y)] then
      skipped[#skipped + 1] = { index = i - 1, name = e.name }
    end
  end

  local id = record_placement(p, ghosts)
  return { placement_id = id, ghost_count = (count_ghosts(ghosts)), skipped = skipped }
end

function M.clear_placement(a)
  local p = players.get(a)
  check_allowed(p, a)
  local id = args.number(a, "placement_id")
  local pl = (storage.fmcp_placements or {})[id]
  if not pl then fail("unknown_placement", "no placement " .. string.format("%d", id)) end
  local removed = 0
  for _, g in pairs(pl.ghosts) do
    if ghost_kind(g) then
      g.destroy()
      removed = removed + 1
    end
  end
  storage.fmcp_placements[id] = nil
  return { removed = removed }
end

return M
