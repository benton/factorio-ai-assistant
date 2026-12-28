-- settings: an entity's configuration in one line, the same text the Go
-- library's blueprint.Describe gives for a blueprint entity (contract tests
-- hold the two equal). describe works on blueprint-shaped tables; of turns a
-- live entity into one.
local M = {}

local function num(v)
  if v == math.floor(v) then return string.format("%d", v) end
  return tostring(v)
end

local function sig_text(name, quality)
  if quality == nil or quality == "" or quality == "normal" then return name end
  return name .. "@" .. quality
end

local function sig(s)
  if s == nil then return "?" end
  return sig_text(s.name, s.quality)
end

local function net(n)
  if n == nil then return "" end
  local red, green = n.red == nil or n.red, n.green == nil or n.green
  if red and not green then return "[red]" end
  if green and not red then return "[green]" end
  return ""
end

local function cond(c)
  local cmp = c.comparator
  if cmp == nil or cmp == "" then cmp = "<" end
  local right = "0"
  if c.second_signal ~= nil then
    right = sig(c.second_signal) .. net(c.second_signal_networks)
  elseif c.constant ~= nil then
    right = num(c.constant)
  end
  return sig(c.first_signal) .. net(c.first_signal_networks) .. " " .. cmp .. " " .. right
end

local function decider(d)
  local cs = {}
  for i, c in ipairs(d.conditions or {}) do
    local join = ""
    if i > 1 then
      join = c.compare_type
      if join == nil or join == "" then join = "or" end
      join = " " .. join .. " "
    end
    cs[#cs + 1] = join .. cond(c)
  end
  local outs = {}
  for _, o in ipairs(d.outputs or {}) do
    local v = "input"
    if o.copy_count_from_input == false then v = o.constant ~= nil and num(o.constant) or "1" end
    outs[#outs + 1] = sig(o.signal) .. net(o.networks) .. "=" .. v
  end
  local t = "decider: " .. table.concat(cs) .. " → " .. table.concat(outs, ", ")
  if d.else_outputs and #d.else_outputs > 0 then t = t .. string.format(" else %d outputs", #d.else_outputs) end
  return t
end

local function operand(s, n, k)
  if s ~= nil then return sig(s) .. net(n) end
  if k ~= nil then return num(k) end
  return "0"
end

local function arithmetic(a)
  local op = a.operation
  if op == nil or op == "" then op = "*" end
  return "arithmetic: " .. operand(a.first_signal, a.first_signal_networks, a.first_constant) .. " " .. op .. " " ..
    operand(a.second_signal, a.second_signal_networks, a.second_constant) .. " → " .. sig(a.output_signal)
end

local function sections(l)
  local parts = {}
  for _, s in ipairs(l.sections or {}) do
    local fs = {}
    for _, f in ipairs(s.filters or {}) do
      local t = sig_text(f.name, f.quality) .. "=" .. num(f.count or 0)
      if f.import_from ~= nil and f.import_from ~= "" then t = t .. " from " .. f.import_from end
      fs[#fs + 1] = t
    end
    local group = s.group ~= nil and s.group ~= "" and s.group or nil
    if #fs > 0 or group then
      local t = table.concat(fs, ", ")
      if group then t = "[" .. group .. "] " .. t end
      if s.active == false then t = t .. " (off)" end
      parts[#parts + 1] = t
    end
  end
  return table.concat(parts, "; ")
end

local function modules(items)
  local counts, keys = {}, {}
  for _, p in ipairs(items or {}) do
    if p.id and string.find(p.id.name, "module", 1, true) then
      local k = sig_text(p.id.name, p.id.quality)
      if counts[k] == nil then
        counts[k] = 0
        keys[#keys + 1] = k
      end
      for _, pos in ipairs((p.items or {}).in_inventory or {}) do counts[k] = counts[k] + (pos.count or 1) end
    end
  end
  table.sort(keys)
  local out = {}
  for _, k in ipairs(keys) do out[#out + 1] = k .. "×" .. string.format("%d", counts[k]) end
  return table.concat(out, ", ")
end

-- describe renders a blueprint-shaped entity table; "" when it has no settings.
function M.describe(e)
  local parts = {}
  local cb = e.control_behavior
  if cb then
    if cb.decider_conditions then
      parts[#parts + 1] = decider(cb.decider_conditions)
    elseif cb.arithmetic_conditions then
      parts[#parts + 1] = arithmetic(cb.arithmetic_conditions)
    elseif cb.sections then
      local t = sections(cb.sections)
      if t ~= "" then parts[#parts + 1] = "constant: " .. t end
    end
  end
  if e.recipe and e.recipe ~= "" then parts[#parts + 1] = "recipe: " .. sig_text(e.recipe, e.recipe_quality) end
  local filters = e.filters or {}
  if e.filter and e.filter.name then
    filters = { table.unpack and table.unpack(filters) or unpack(filters) }
    filters[#filters + 1] = e.filter
  end
  if #filters > 0 then
    local names = {}
    for i, f in ipairs(filters) do names[i] = sig_text(f.name, f.quality) end
    local label = e.filter_mode == "blacklist" and "filters(blacklist)" or "filters"
    parts[#parts + 1] = label .. ": " .. table.concat(names, ", ")
  end
  if e.request_filters then
    local t = sections(e.request_filters)
    if t ~= "" then parts[#parts + 1] = "requests: " .. t end
  end
  local m = modules(e.items)
  if m ~= "" then parts[#parts + 1] = "modules: " .. m end
  if cb and cb.circuit_condition and (cb.circuit_enabled == true or cb.circuit_condition_enabled == true) then
    parts[#parts + 1] = "enabled if " .. cond(cb.circuit_condition)
  end
  return table.concat(parts, "; ")
end

-- try reads a field or calls a method that may not exist on this entity type
-- (LuaEntity raises on unknown members).
local function try(f)
  local ok, v = pcall(f)
  if ok then return v end
end

local function name_of(x)
  if x == nil or type(x) == "string" then return x end
  return x.name
end

-- live_sections reads a LuaLogisticSections owner (constant combinator
-- behaviour or logistic point) as blueprint sections.
local function live_sections(owner)
  local n = try(function() return owner.sections_count end) or 0
  local out = {}
  for i = 1, n do
    local s = owner.get_section(i)
    local fs = {}
    for j = 1, s.filters_count or 0 do
      local f = s.get_slot(j)
      local v = f and f.value
      if v and v.name then
        fs[#fs + 1] = { name = v.name, quality = name_of(v.quality), count = f.min or 0, import_from = name_of(f.import_from) }
      end
    end
    out[#out + 1] = { group = s.group, active = s.active, filters = fs }
  end
  return { sections = out }
end

local RECIPE_TYPES = { ["assembling-machine"] = true, furnace = true, ["rocket-silo"] = true }

-- of builds the blueprint-shaped settings of a live entity.
function M.of(e)
  local t = {}
  local cb = try(function() return e.get_control_behavior() end)
  if cb then
    local c = {}
    if e.type == "decider-combinator" then
      c.decider_conditions = try(function() return cb.parameters end)
    elseif e.type == "arithmetic-combinator" then
      c.arithmetic_conditions = try(function() return cb.parameters end)
    elseif e.type == "constant-combinator" then
      c.sections = live_sections(cb)
    else
      c.circuit_condition = try(function() return cb.circuit_condition end)
      c.circuit_enabled = try(function() return cb.circuit_enable_disable end)
      c.circuit_condition_enabled = try(function() return cb.circuit_condition_enabled end)
    end
    t.control_behavior = c
  end
  if RECIPE_TYPES[e.type] then
    local r, q = e.get_recipe()
    if r then t.recipe, t.recipe_quality = name_of(r), name_of(q) end
  end
  if e.type == "inserter" and try(function() return e.use_filters end) then
    local fs = {}
    for i = 1, e.filter_slot_count or 0 do
      local f = e.get_filter(i)
      if f and f.name then fs[#fs + 1] = { name = name_of(f.name), quality = name_of(f.quality) } end
    end
    t.filters, t.filter_mode = fs, try(function() return e.inserter_filter_mode end)
  elseif e.type == "splitter" then
    local f = try(function() return e.splitter_filter end)
    if f and f.name then t.filter = { name = name_of(f.name), quality = name_of(f.quality) } end
  end
  local point = try(function() return e.get_requester_point() end)
  if point then t.request_filters = live_sections(point) end
  local inv = try(function() return e.get_module_inventory() end)
  if inv then
    local items = {}
    for _, it in ipairs(inv.get_contents() or {}) do
      items[#items + 1] = { id = { name = it.name, quality = name_of(it.quality) }, items = { in_inventory = { { count = it.count } } } }
    end
    t.items = items
  end
  return t
end

return M
