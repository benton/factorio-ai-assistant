local args = require("fmcp.args")
local players = require("fmcp.players")
local library = require("fmcp.library")
local fail = require("fmcp.envelope").fail

local M = {}

M.MAX_ENTITIES = 5000 -- keep in step with domain.MaxEntities; placement uses it too

-- entities validates a domain entity list: [{name, position, direction?}].
function M.entities(a)
  local list = args.list(a, "entities")
  local out = {}
  for i, e in ipairs(list) do
    if type(e) ~= "table" or type(e.name) ~= "string" then
      fail("bad_request", "entities[" .. (i - 1) .. "].name must be a string")
    end
    local d = e.direction or 0
    if type(d) ~= "number" then fail("bad_request", "entities[" .. (i - 1) .. "].direction must be a number") end
    out[i] = { name = e.name, position = args.position(e.position, "entities[" .. (i - 1) .. "].position"), direction = d }
  end
  return out
end

-- library_ref resolves a request's library_path to {rec, source}; nil when the
-- request carries a design (entities) instead. Exactly one of the two is required.
-- A preview, a non-blueprint, a changed expected_checksum or (with max) more than
-- max entities fails before any side effect.
function M.library_ref(a, max)
  if a.library_path == nil then return nil end
  if a.entities ~= nil then fail("bad_request", "library_path and entities are mutually exclusive") end
  local path = args.string(a, "library_path")
  local expected = args.string(a, "expected_checksum", true)
  local rec, names = library.resolve(path)
  if rec == nil then fail("bad_request", "library_path must name a blueprint, not the library root") end
  if rec.is_preview then fail("record_preview", "record is a preview and cannot be read") end
  if rec.type ~= "blueprint" then
    fail("bad_request", "only blueprints can be used, not " .. tostring(library.WIRE[rec.type] or rec.type))
  end
  local sum = library.checksum(rec)
  if expected ~= nil and expected ~= sum then
    fail("record_changed", "record at " .. path .. " changed (checksum " .. sum .. ")")
  end
  local n = max and rec.get_blueprint_entity_count() or 0
  if max and n > max then
    fail("bad_request", string.format("blueprint has %d entities, more than %d", n, max))
  end
  return { rec = rec, source = { path = path, names = names, checksum = sum } }
end

-- string_ref imports a request's blueprint_string into a script stack once and
-- returns a record-like {rec} that placement and dry run use like a library
-- record. Books and invalid strings fail with invalid_blueprint.
function M.string_ref(a, max)
  if a.entities ~= nil then fail("bad_request", "blueprint_string and entities are mutually exclusive") end
  local s = args.string(a, "blueprint_string")
  local inv = game.create_inventory(1)
  local st = inv[1]
  local rc = st.import_stack(s)
  local ok = rc == 0 and st.is_blueprint
  local ents = ok and (st.get_blueprint_entities() or {}) or nil
  local n = ok and st.get_blueprint_entity_count() or 0
  inv.destroy()
  if not ok then fail("invalid_blueprint", "not a single importable blueprint (import_stack returned " .. string.format("%d", rc) .. ")") end
  if max and n > max then fail("bad_request", string.format("blueprint has %d entities, more than %d", n, max)) end
  return { rec = { type = "blueprint", is_preview = false, export_record = function() return s end,
    get_blueprint_entities = function() return ents end, get_blueprint_entity_count = function() return n end } }
end

-- blueprint_ref is library_ref, or string_ref when the request has blueprint_string.
function M.blueprint_ref(a, max)
  if a.blueprint_string ~= nil and a.library_path == nil then return M.string_ref(a, max) end
  return M.library_ref(a, max)
end

local function out_of_map(surface, pos)
  local tile = surface.get_tile(pos.x, pos.y)
  return not (tile and tile.valid) or tile.name == "out-of-map"
end

function M.dry_run(a)
  local p = players.get(a)
  local c = players.character(p)
  local origin = args.position(a.origin, "origin")
  local ref = M.blueprint_ref(a, M.MAX_ENTITIES)
  local list = {}
  if ref then
    for i, e in ipairs(ref.rec.get_blueprint_entities() or {}) do
      list[i] = { name = e.name, position = { x = e.position.x, y = e.position.y }, direction = e.direction or 0 }
    end
  else
    list = M.entities(a)
  end
  local surface = p.surface
  local results, need = {}, {}
  for i, e in ipairs(list) do
    local r = { index = i - 1, placeable = true }
    local proto = prototypes.entity[e.name]
    local pos = { x = origin.x + e.position.x, y = origin.y + e.position.y }
    if not proto then
      r.placeable, r.reason = false, "unknown_entity"
    else
      local item = (proto.items_to_place_this or {})[1]
      if item then need[item.name] = (need[item.name] or 0) + (item.count or 1) end
      if out_of_map(surface, pos) then
        r.placeable, r.reason = false, "out_of_map"
      elseif not surface.can_place_entity{ name = e.name, position = pos, direction = e.direction,
          force = p.force, build_check_type = defines.build_check_type.manual } then
        r.placeable, r.reason = false, "collision"
      end
    end
    results[i] = r
  end
  local have = players.counts(c.get_inventory(defines.inventory.character_main))
  local missing = {}
  for name, n in pairs(need) do
    local short = n - (have[name] or 0)
    if short > 0 then missing[name] = short end
  end
  if ref then return M.group(list, results, missing, ref.source) end
  return { results = results, missing_items = missing }
end

-- group condenses a library dry run: counts, plus unplaceable entities grouped by
-- name and reason (sorted), instead of one result per entity.
function M.group(list, results, missing, source)
  local ok, groups = 0, {}
  for i, r in ipairs(results) do
    if r.placeable then ok = ok + 1
    else
      local k = list[i].name .. "\0" .. tostring(r.reason)
      groups[k] = groups[k] or { name = list[i].name, reason = r.reason, count = 0 }
      groups[k].count = groups[k].count + 1
    end
  end
  local unplaceable = {}
  for _, g in pairs(groups) do unplaceable[#unplaceable + 1] = g end
  table.sort(unplaceable, function(x, y)
    if x.name ~= y.name then return x.name < y.name end
    return tostring(x.reason) < tostring(y.reason)
  end)
  return { total = #results, placeable_count = ok, unplaceable = #unplaceable > 0 and unplaceable or nil,
           missing_items = missing, source = source }
end

return M
