-- Read access to the save's "Game blueprints" library (game.blueprints).
-- Paths are Factorio's own 1-based indices joined by "/" ("3", "3/2/7"); the
-- library root is "".
local args = require("fmcp.args")
local fail = require("fmcp.envelope").fail

local M = {}

local WIRE = {
  blueprint = "blueprint", ["blueprint-book"] = "book",
  ["deconstruction-planner"] = "deconstruction", ["upgrade-planner"] = "upgrade",
}
M.WIRE = WIRE
local MAX_NODES, MAX_BLUEPRINTS, DESC_MAX = 500, 20, 200

local function join(path, key)
  if path == nil then return nil end
  if path == "" then return key end
  return path .. "/" .. key
end

local function is_book(rec) return rec.type == "blueprint-book" and not rec.is_preview end

-- children lists a book's (or, for nil, the library's) records in key order.
local function children(rec)
  local out = {}
  if rec == nil then
    for i, r in ipairs(game.blueprints) do
      if r.valid then out[#out + 1] = { key = string.format("%d", i), rec = r } end
    end
    return out
  end
  if not is_book(rec) then return out end
  local keys = {}
  for k in pairs(rec.contents) do keys[#keys + 1] = k end
  table.sort(keys)
  for _, k in ipairs(keys) do
    local r = rec.contents[k]
    if r and r.valid then out[#out + 1] = { key = string.format("%d", k), rec = r } end
  end
  return out
end

-- hash is a 32-bit string hash as 8 lowercase hex digits, in plain arithmetic:
-- h = (h * 31 + byte) mod 2^32 over every byte. It reads 16 bytes per string.byte
-- call and reduces once per 4 bytes (h * 31^4 + ... stays below 2^53, so the
-- doubles are exact and the result equals the byte-at-a-time loop).
local M32 = 4294967296
local byte = string.byte
local function hash(s)
  local h, n, i = 0, #s, 1
  while i + 15 <= n do
    local a, b, c, d, e, f, g, k, a2, b2, c2, d2, e2, f2, g2, k2 = byte(s, i, i + 15)
    h = ((((h * 31 + a) * 31 + b) * 31 + c) * 31 + d) % M32
    h = ((((h * 31 + e) * 31 + f) * 31 + g) * 31 + k) % M32
    h = ((((h * 31 + a2) * 31 + b2) * 31 + c2) * 31 + d2) % M32
    h = ((((h * 31 + e2) * 31 + f2) * 31 + g2) * 31 + k2) % M32
    i = i + 16
  end
  for j = i, n do h = (h * 31 + byte(s, j)) % M32 end
  return string.format("%08x", h)
end

-- sum returns the record's checksum (nil for previews); memo, keyed by path, is optional.
local function sum(rec, path, memo)
  if rec and rec.is_preview then return nil end
  if memo and memo[path] then return memo[path] end
  local c
  if rec == nil or rec.type == "blueprint-book" then -- nil is the library root
    local parts = {}
    for _, ch in ipairs(children(rec)) do
      parts[#parts + 1] = ch.key .. ":" .. (sum(ch.rec, join(path, ch.key), memo) or "preview")
    end
    c = hash(table.concat(parts, ","))
  else
    c = hash(rec.export_record())
  end
  if memo then memo[path] = c end
  return c
end

function M.checksum(rec) return sum(rec) end

-- resolve returns the record at path and the labels along it. The root ("")
-- resolves to a nil record.
function M.resolve(path)
  local function bad() fail("bad_request", "path must be indices joined by '/', e.g. \"3/2\"") end
  if type(path) ~= "string" then bad() end
  if path ~= "" then
    for seg in (path .. "/"):gmatch("([^/]*)/") do
      if not seg:match("^%d+$") then bad() end
    end
  end
  local rec, names = nil, {}
  for seg in path:gmatch("%d+") do
    local k = tonumber(seg)
    local nxt
    if rec == nil then nxt = game.blueprints[k]
    elseif is_book(rec) then nxt = rec.contents[k] end
    if not (nxt and nxt.valid) then fail("record_not_found", "no record at " .. path) end
    rec = nxt
    names[#names + 1] = rec.label or ""
  end
  return rec, names
end

-- copy_into imports a blueprint record into a cursor stack.
function M.copy_into(stack, rec)
  if rec == nil or rec.is_preview then
    fail("record_preview", "record is a preview and cannot be read")
  end
  if rec.type ~= "blueprint" then
    fail("bad_request", "only blueprints can be copied, not " .. tostring(WIRE[rec.type] or rec.type))
  end
  local rc = stack.import_stack(rec.export_record())
  if rc ~= 0 then
    fail("invalid_blueprint", "import_stack returned " .. string.format("%d", rc))
  end
end

local function description(rec)
  local d
  if rec.type == "blueprint" or rec.type == "blueprint-book" then d = rec.blueprint_description
  else d = rec.planner_description end
  if type(d) ~= "string" or d == "" then return nil end
  if #d <= DESC_MAX then return d end
  local cut = DESC_MAX
  while cut > 0 do -- do not cut inside a UTF-8 sequence
    local b = d:byte(cut + 1)
    if b and b >= 128 and b < 192 then cut = cut - 1 else break end
  end
  return d:sub(1, cut) .. "…"
end

local function known_arg(a)
  local k = a.known
  if k == nil then return {} end
  if type(k) ~= "table" then fail("bad_request", "known must be an object of path -> checksum") end
  return k
end

-- shape returns how many records lie below rec (nil = root) and the depth of the
-- deepest one (0 for a leaf); memo is keyed by path.
local function shape(rec, path, memo)
  if memo[path] then return memo[path][1], memo[path][2] end
  local n, h = 0, 0
  for _, ch in ipairs(children(rec)) do
    local cn, chh = shape(ch.rec, join(path, ch.key), memo)
    n, h = n + 1 + cn, math.max(h, chh + 1)
  end
  memo[path] = { n, h }
  return n, h
end

-- list_game_blueprints lists the subtree at path. A node whose checksum the caller
-- knows comes back as {path, checksum, unchanged} only when the listing would
-- otherwise hold its whole subtree (no depth cut, no truncation); a node whose
-- subtree is not shown in full carries partial = true and no checksum, so it can
-- never be passed back as known.
function M.list_game_blueprints(a)
  local path = args.string(a, "path", true) or ""
  local depth = args.number(a, "depth", 0)
  if depth < 0 then fail("bad_request", "depth must be >= 0") end
  local known = known_arg(a)
  local root, names = M.resolve(path)
  local memo, shapes, count, truncated = {}, {}, 0, false

  -- complete reports whether a node at level, with its whole subtree, still fits.
  local function complete(rec, p, level)
    local n, h = shape(rec, p, shapes)
    return (depth == 0 or level + h <= depth) and count + n <= MAX_NODES
  end

  local function build(rec, p, level)
    local n = { path = p }
    local cs = sum(rec, p, memo)
    if cs and known[p] == cs and complete(rec, p, level) then
      n.checksum, n.unchanged = cs, true
      return n
    end
    if rec == nil then
      n.checksum = cs
    else
      n.type = WIRE[rec.type]
      if rec.label and rec.label ~= "" then n.label = rec.label end
      if rec.is_preview then
        n.preview = true
        return n
      end
      n.description = description(rec)
      n.checksum = cs
      if rec.type == "blueprint" then
        local c = rec.get_blueprint_entity_count()
        if c > 0 then n.entities = c end
      end
    end
    local kids = children(rec)
    if #kids == 0 then return n end
    n.child_count = #kids
    if depth ~= 0 and level >= depth then
      n.partial, n.checksum = true, nil
      return n
    end
    n.children = {}
    for _, ch in ipairs(kids) do
      if count >= MAX_NODES then
        truncated, n.partial = true, true
        break
      end
      count = count + 1
      local c = build(ch.rec, join(p, ch.key), level + 1)
      if c.partial then n.partial = true end
      n.children[#n.children + 1] = c
    end
    if #n.children == 0 then n.children = nil end
    if n.partial then n.checksum = nil end
    return n
  end

  local out = build(root, path, 0)
  if path ~= "" then out.names = names end
  return { root = out, truncated = truncated or nil }
end

local function ceil(v) return math.ceil(v) + 0 end
local function floor(v) return math.floor(v) + 0 end

local function summarize(rec)
  local counts, recipes, tiles = {}, {}, {}
  local minx, miny, maxx, maxy
  local function extend(x0, y0, x1, y1)
    if minx == nil then minx, miny, maxx, maxy = x0, y0, x1, y1 return end
    minx, miny = math.min(minx, x0), math.min(miny, y0)
    maxx, maxy = math.max(maxx, x1), math.max(maxy, y1)
  end
  local wires = false
  for _, e in ipairs(rec.get_blueprint_entities() or {}) do
    counts[e.name] = (counts[e.name] or 0) + 1
    if e.recipe then recipes[e.recipe] = (recipes[e.recipe] or 0) + 1 end
    if e.wires then wires = true end
    local proto = prototypes.entity[e.name]
    local box = proto and proto.collision_box
    local lt = box and box.left_top or { x = 0, y = 0 }
    local rb = box and box.right_bottom or { x = 0, y = 0 }
    extend(e.position.x + lt.x, e.position.y + lt.y, e.position.x + rb.x, e.position.y + rb.y)
  end
  for _, t in ipairs(rec.get_blueprint_tiles() or {}) do
    tiles[t.name] = (tiles[t.name] or 0) + 1
    extend(t.position.x, t.position.y, t.position.x + 1, t.position.y + 1)
  end
  local cost = {}
  for _, c in ipairs(rec.cost_to_build or {}) do
    local q = type(c.quality) == "table" and c.quality.name or c.quality
    local name = (q and q ~= "normal") and (c.name .. "@" .. q) or c.name
    cost[#cost + 1] = { name = name, count = c.count }
  end
  local s = {
    entity_counts = counts, recipes = recipes, tiles = tiles, cost = cost,
    footprint = { left_top = { x = floor(minx or 0), y = floor(miny or 0) },
                  right_bottom = { x = ceil(maxx or 0), y = ceil(maxy or 0) } },
  }
  for _, k in ipairs({ "recipes", "tiles", "cost" }) do
    if next(s[k]) == nil then s[k] = nil end
  end
  local snap = rec.blueprint_snap_to_grid
  if snap then s.snap_to_grid = { x = snap.x, y = snap.y } end
  if rec.blueprint_absolute_snapping then s.absolute_snapping = true end
  if wires then s.wires = true end
  return s
end

function M.inspect_game_blueprints(a)
  local paths = args.list(a, "paths")
  local detail = args.string(a, "detail", true) or "summary"
  if detail ~= "summary" and detail ~= "full" then fail("bad_request", "detail must be summary or full") end
  local limit = args.limit(a)
  local offset = args.number(a, "offset", 0)
  if offset < 0 then fail("bad_request", "offset must be >= 0") end
  offset = math.floor(offset)
  local known = known_arg(a)
  if #paths == 0 or #paths > MAX_BLUEPRINTS then
    fail("bad_request", "paths must hold 1.." .. MAX_BLUEPRINTS .. " entries")
  end

  -- Books expanding past MAX_BLUEPRINTS keep the first ones and set truncated.
  local targets, truncated = {}, false
  local function add(t)
    if #targets >= MAX_BLUEPRINTS then
      truncated = true
      return
    end
    targets[#targets + 1] = t
  end
  local function expand(rec, p, names)
    if truncated then return end
    if rec == nil or is_book(rec) then
      for _, ch in ipairs(children(rec)) do
        local n = {}
        for i, v in ipairs(names) do n[i] = v end
        n[#n + 1] = ch.rec.label or ""
        expand(ch.rec, join(p, ch.key), n)
      end
    else
      add({ path = p, rec = rec, names = names })
    end
  end
  for _, p in ipairs(paths) do
    if type(p) ~= "string" then fail("bad_request", "paths must be strings") end
    local ok, rec, names = pcall(M.resolve, p)
    if ok then
      expand(rec, p, names)
    elseif type(rec) == "table" and rec.code then
      add({ path = p, err = { code = rec.code, message = rec.message } })
    else
      error(rec, 0)
    end
  end

  local memo, results = {}, {}
  for i, t in ipairs(targets) do
    local r = { path = t.path, names = t.names }
    results[i] = r
    local rec = t.rec
    if t.err then r.error = t.err
    elseif rec.is_preview then
      r.error = { code = "record_preview", message = "record is a preview and cannot be read" }
    elseif rec.type ~= "blueprint" then
      r.error = { code = "bad_request", message = (WIRE[rec.type] or rec.type) .. " records can be listed but not inspected" }
    else
      local cs = sum(rec, t.path, memo)
      r.checksum = cs
      if known[t.path] == cs then
        r.unchanged = true
      else
        r.description = description(rec)
        r.summary = summarize(rec)
        if detail == "full" then
          local all = rec.get_blueprint_entities() or {}
          r.total = #all
          local page = {}
          for j = offset + 1, math.min(offset + limit, #all) do page[#page + 1] = all[j] end
          r.entities = page
        end
      end
    end
  end
  return { results = results, truncated = truncated or nil }
end

return M
