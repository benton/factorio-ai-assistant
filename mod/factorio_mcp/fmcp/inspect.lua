-- inspect_entities and get_selected: read one entity's state, facet by facet.
local args = require("fmcp.args")
local fail = require("fmcp.envelope").fail
local players = require("fmcp.players")
local view = require("fmcp.view")
local settings = require("fmcp.settings")

local M = {}

M.FACETS = { "status", "recipe", "inventories", "fluids", "circuit", "power", "train", "settings" }
-- OPT_IN facets are reported only when include names them.
M.OPT_IN = { settings = true }
M.MAX_TARGETS = 50
M.MAX_SIDE = 512
M.DEFAULT_LIMIT = 20
M.MAX_LIMIT = 50
M.MAX_KEYS = 200
M.MAX_NETWORKS = 20
M.BUDGET = 1500 -- inventory item, fluid and signal keys emitted per call

local RECIPE_TYPES = { ["assembling-machine"] = true, furnace = true, ["rocket-silo"] = true }
local TRAIN_TYPES = { locomotive = true, ["cargo-wagon"] = true, ["fluid-wagon"] = true, ["artillery-wagon"] = true }

-- parse_include turns the include list into a set (nil list: every facet).
local function parse_include(list)
  local set = {}
  if list ~= nil and type(list) ~= "table" then fail("bad_request", "include must be a list") end
  -- An empty list means every facet, as in Go.
  if list == nil or next(list) == nil then list = nil end
  for _, f in ipairs(M.FACETS) do set[f] = list == nil and not M.OPT_IN[f] end
  if list == nil then return set end
  for _, f in ipairs(list) do
    if set[f] == nil then
      fail("bad_request", string.format("unknown facet %q; use %s", tostring(f), table.concat(M.FACETS, ", ")))
    end
    set[f] = true
  end
  return set
end

local function recipe_state(e)
  local out = {}
  local recipe, quality = e.get_recipe()
  if recipe ~= nil then
    out.recipe = view.item_key(view.id_name(recipe), view.id_name(quality))
  end
  if e.type == "furnace" and e.previous_recipe ~= nil then
    local prev = e.previous_recipe
    out.previous = view.item_key(view.id_name(prev.name), view.id_name(prev.quality))
  end
  if not next(out) then return nil end
  local progress, finished = e.crafting_progress, e.products_finished
  if progress and progress ~= 0 then out.progress = progress end
  if finished and finished ~= 0 then out.products_finished = finished end
  return out
end

-- counted runs fn(list, cap) (view.item_counts or view.signals) under the call's
-- shared key budget; the keys it emits are charged to nets.
local function counted(nets, fn, list)
  local cap = math.min(M.MAX_KEYS, nets.left)
  local out, truncated = fn(list, cap)
  for _ in pairs(out) do nets.left = nets.left - 1 end
  if truncated and cap < M.MAX_KEYS then nets.exhausted = true end
  return out, truncated
end

local function inventories(e, nets)
  local out = {}
  for i = 1, e.get_max_inventory_index() or 0 do
    local inv = e.get_inventory(i)
    if inv then
      local items, truncated = counted(nets, view.item_counts, inv.get_contents())
      local state = { items = items }
      local barred = inv.supports_bar()
      if truncated then state.truncated = true end
      if barred then
        state.slots = #inv
        -- Bar-blocked slots are not free; 0 is the diagnosis for a full chest, so always report it.
        state.free = inv.count_empty_stacks(false, false)
        -- An unset bar reads slots+1; report the bar only when one is set.
        local bar = inv.get_bar()
        if bar <= state.slots then state.bar = bar end
      end
      -- An empty slot group (a machine's output) is noise; an empty chest is news.
      if next(items) or barred then out[e.get_inventory_name(i) or tostring(i)] = state end
    end
  end
  if next(out) then return out end
end

-- new_networks starts the per-call table of circuit networks' signals: each
-- network is read once, however many entities and connectors sit on it.
local function new_networks()
  return { map = {}, count = 0, cut = false, left = M.BUDGET, exhausted = false }
end

-- circuit maps each wired connector to its network id and records the network's
-- signals in nets (at most MAX_NETWORKS distinct networks per call).
local function circuit(e, nets)
  local out = {}
  local present = e.get_wire_connectors(false) or {}
  for _, c in ipairs(view.circuit_connectors(e.type)) do
    local net = present[c.id] and e.get_circuit_network(c.id)
    if net then
      out[c.name] = net.network_id
      local k = tostring(net.network_id)
      if nets.map[k] == nil then
        if nets.count >= M.MAX_NETWORKS then
          nets.cut = true
        else
          local signals, truncated = counted(nets, view.signals, net.signals)
          nets.map[k] = { signals = signals, truncated = truncated or nil }
          nets.count = nets.count + 1
        end
      end
    end
  end
  if next(out) then return out end
end

local function power(e)
  local net, buffer = e.electric_network_id, e.electric_buffer_size
  if net == nil and buffer == nil then return nil end
  local out = { network_id = net, connected = e.is_connected_to_electric_network() and true or false }
  if buffer and buffer ~= 0 then
    out.buffer_j = buffer
    out.energy_j = e.energy -- 0 means empty: report it
  end
  return out
end

-- detail reports e's identity and the requested facets (include: set, nil = all).
-- Facets that don't apply to the entity are skipped. Another force's entity
-- yields identity and force only. nets collects circuit networks (see new_networks).
function M.detail(p, e, include, nets)
  include = include or parse_include(nil)
  nets = nets or new_networks()
  local out = view.identity(e)
  if not view.own(p, e) then
    out.force = e.force.name
    return out
  end
  if include.status then
    out.status = view.status_name(e)
    if e.health and e.max_health and e.health < e.max_health then out.health = e.health end
    local q = view.id_name(e.quality)
    if q and q ~= "normal" then out.quality = q end
  end
  if include.recipe and RECIPE_TYPES[e.type] then out.recipe = recipe_state(e) end
  if include.inventories then out.inventories = inventories(e, nets) end
  if include.fluids then
    local f = e.get_fluid_contents()
    if f and next(f) then
      local names = {}
      for n in pairs(f) do names[#names + 1] = n end
      table.sort(names)
      local kept = {}
      for _, n in ipairs(names) do
        if nets.left <= 0 then
          nets.exhausted = true
          break
        end
        kept[n] = f[n]
        nets.left = nets.left - 1
      end
      if next(kept) then out.fluids = kept end
    end
  end
  if include.circuit then out.circuit = circuit(e, nets) end
  if include.power then out.power = power(e) end
  if include.settings then
    local t = settings.describe(settings.of(e))
    if t ~= "" then out.settings = t end
  end
  if include.train and TRAIN_TYPES[e.type] and e.train then
    out.train = { id = e.train.id, state = view.train_state_name(e.train.state) }
  end
  return out
end

local function target(v, i)
  if type(v) ~= "table" then fail("bad_request", "entities[" .. i .. "] must be {name, position}") end
  return { name = args.string(v, "name"), position = args.position(v.position, "entities[" .. i .. "].position") }
end

local MESSAGES = {
  not_found = "no such entity at that position on the player's surface",
  not_visible = "entity is in a chunk the player's force has not charted",
}

function M.inspect_entities(a)
  local p = players.get(a)
  local include = parse_include(a.include)
  if (a.entities == nil) == (a.area == nil) then fail("bad_request", "give exactly one of entities or area") end
  local out, truncated, uncharted, nets = {}, false, false, new_networks()
  if a.entities ~= nil then
    local list = args.list(a, "entities")
    if #list < 1 or #list > M.MAX_TARGETS then
      fail("bad_request", "entities must hold 1.." .. M.MAX_TARGETS .. " targets")
    end
    for i, v in ipairs(list) do
      local t = target(v, i)
      local e, code = view.resolve(p, t)
      if e then
        out[i] = M.detail(p, e, include, nets)
      else
        out[i] = { name = t.name, position = t.position, error = { code = code, message = MESSAGES[code] } }
      end
    end
  else
    local area = args.area(a, "area")
    local limit = args.number(a, "limit", M.DEFAULT_LIMIT)
    if limit < 1 or limit > M.MAX_LIMIT then fail("bad_request", "limit must be 1.." .. M.MAX_LIMIT) end
    view.check_area(area, M.MAX_SIDE)
    local list
    list, truncated, uncharted = view.scan(p, area, {
      force = p.force, name = args.string(a, "name", true), type = args.string(a, "type", true) }, math.floor(limit))
    for i, e in ipairs(list) do out[i] = M.detail(p, e, include, nets) end
  end
  return { entities = out, networks = nets.map, networks_truncated = nets.cut or nil, budget_exhausted = nets.exhausted or nil,
    truncated = truncated, uncharted = uncharted }
end

function M.get_selected(a)
  local p = players.get(a)
  local pos = p.position
  local out = { position = { x = pos.x, y = pos.y }, surface = p.surface.name }
  local nets = new_networks()
  local sel = p.selected
  if sel and sel.valid then out.selected = M.detail(p, sel, nil, nets) end
  local opened = p.opened
  if p.opened_gui_type == defines.gui_type.entity and opened and opened.valid then
    out.opened = M.detail(p, opened, nil, nets)
  end
  out.networks = nets.map
  out.networks_truncated = nets.cut or nil
  out.budget_exhausted = nets.exhausted or nil
  return out
end

return M
