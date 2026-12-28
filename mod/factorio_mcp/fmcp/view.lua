-- Shared helpers for read-only game-state views: name tables, item/signal keys,
-- chart-visibility rules and entity lookup.
local fail = require("fmcp.envelope").fail

local M = {}

-- inverse maps a defines table {name = value} to {[value] = name}.
function M.inverse(t)
  local out = {}
  for k, v in pairs(t or {}) do out[v] = k end
  return out
end

local cache = {}
local function inv(key, get)
  if not cache[key] then cache[key] = M.inverse(get()) end
  return cache[key]
end

function M.status_name(e)
  if e.status == nil then return nil end
  return inv("status", function() return defines.entity_status end)[e.status]
end

function M.train_state_name(s)
  if s == nil then return nil end
  return inv("train", function() return defines.train_state end)[s]
end

local COMBINATORS = { ["arithmetic-combinator"] = true, ["decider-combinator"] = true, ["selector-combinator"] = true }
local PLAIN = { "circuit_red", "circuit_green" }
local COMBINATOR = { "combinator_input_red", "combinator_input_green", "combinator_output_red", "combinator_output_green" }

-- circuit_connectors lists {name, id} for the circuit wire connectors an entity of
-- this type can have. Ids are not unique across kinds (a combinator's input ids can
-- equal circuit ids), so names come from the entity type, never from the id; copper
-- ids are never listed.
function M.circuit_connectors(etype)
  local names = COMBINATORS[etype] and COMBINATOR or PLAIN
  local out = {}
  for i, n in ipairs(names) do out[i] = { name = n, id = defines.wire_connector_id[n] } end
  return out
end

-- id_name reads a RecipeID / QualityID / prototype value: a string or an object with .name.
function M.id_name(v)
  if v == nil then return nil end
  if type(v) == "string" then return v end
  return v.name
end

function M.item_key(name, quality)
  if quality and quality ~= "normal" then return name .. "@" .. quality end
  return name
end

-- item_counts sums {name, quality, count} entries by key, stopping at cap distinct keys.
function M.item_counts(list, cap)
  local out, n, truncated = {}, 0, false
  for _, s in pairs(list or {}) do
    local key = M.item_key(s.name, s.quality)
    if out[key] == nil then
      if cap and n >= cap then
        truncated = true
      else
        out[key] = s.count
        n = n + 1
      end
    else
      out[key] = out[key] + s.count
    end
  end
  return out, truncated
end

-- signal_key keys a SignalID: items bare (name@quality when not normal), others type:name.
function M.signal_key(sig)
  local t = sig.type
  if t == nil or t == "item" then return M.item_key(sig.name, sig.quality) end
  return t .. ":" .. M.item_key(sig.name, sig.quality)
end

-- signals sums {signal, count} entries by signal_key, stopping at cap distinct keys.
function M.signals(list, cap)
  local out, n, truncated = {}, 0, false
  for _, s in pairs(list or {}) do
    local key = M.signal_key(s.signal or s)
    if out[key] == nil then
      if cap and n >= cap then
        truncated = true
      else
        out[key] = s.count
        n = n + 1
      end
    else
      out[key] = out[key] + s.count
    end
  end
  return out, truncated
end

-- charted returns a memoised chunk test over the player's force.
function M.charted(p)
  local surface, force, memo = p.surface, p.force, {}
  return function(cx, cy)
    local k = cx .. "," .. cy
    if memo[k] == nil then memo[k] = force.is_chunk_charted(surface, { x = cx, y = cy }) end
    return memo[k]
  end
end

function M.check_area(area, max_side)
  local w = area.right_bottom.x - area.left_top.x
  local h = area.right_bottom.y - area.left_top.y
  if w <= 0 or h <= 0 then fail("bad_request", "area must have positive size") end
  if w > max_side or h > max_side then
    fail("area_too_large", string.format("area %gx%g exceeds %dx%d tiles", w, h, max_side, max_side))
  end
end

-- scan lists entities in area from charted chunks only. An entity straddling a
-- chunk edge is reported once; one whose centre lies in an uncharted chunk is
-- omitted. Returns list, truncated (more than cap), uncharted (some chunk skipped).
function M.scan(p, area, filter, cap)
  local surface = p.surface
  local is_charted = M.charted(p)
  local out, seen, uncharted, truncated = {}, {}, false, false
  local x0, y0 = math.floor(area.left_top.x / 32), math.floor(area.left_top.y / 32)
  local x1, y1 = math.ceil(area.right_bottom.x / 32) - 1, math.ceil(area.right_bottom.y / 32) - 1
  for cy = y0, y1 do
    for cx = x0, x1 do
      if not is_charted(cx, cy) then
        uncharted = true
      elseif not truncated then
        local q = {}
        for k, v in pairs(filter or {}) do q[k] = v end
        q.area = {
          { x = math.max(area.left_top.x, cx * 32), y = math.max(area.left_top.y, cy * 32) },
          { x = math.min(area.right_bottom.x, (cx + 1) * 32), y = math.min(area.right_bottom.y, (cy + 1) * 32) },
        }
        q.limit = cap + 1
        for _, e in ipairs(surface.find_entities_filtered(q)) do
          local pos = e.position
          local k = e.name .. "@" .. pos.x .. "," .. pos.y
          if not seen[k] and is_charted(math.floor(pos.x / 32), math.floor(pos.y / 32)) then
            seen[k] = true
            if #out == cap then
              truncated = true
              break
            end
            out[#out + 1] = e
          end
        end
      end
    end
  end
  return out, truncated, uncharted
end

-- visible: the entity is on the player's surface and its centre chunk is charted.
function M.visible(p, e)
  if not (e and e.valid) then return false end
  if e.surface.index ~= p.surface.index then return false end
  local pos = e.position
  return M.charted(p)(math.floor(pos.x / 32), math.floor(pos.y / 32)) and true or false
end

function M.own(p, e)
  return e.force.index == p.force.index
end

function M.identity(e)
  local pos = e.position
  return { unit_number = e.unit_number, name = e.name, type = e.type, position = { x = pos.x, y = pos.y } }
end

-- resolve finds the entity t = {name, position}; returns e or nil, code.
function M.resolve(p, t)
  local e = p.surface.find_entity(t.name, t.position)
  if not (e and e.valid) then return nil, "not_found" end
  if not M.visible(p, e) then return nil, "not_visible" end
  return e
end

return M
