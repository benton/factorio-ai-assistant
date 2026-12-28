local C = require("common")

local TYPES = { "assembling-machine", "furnace", "rocket-silo", "lab", "mining-drill", "inserter", "boiler",
  "generator", "burner-generator", "reactor", "pump", "offshore-pump", "beacon", "roboport", "radar",
  "agricultural-tower", "asteroid-collector", "fusion-reactor", "fusion-generator" }

local function same(a, b)
  if #a ~= #b then return false end
  for i = 1, #a do if a[i] ~= b[i] then return false end end
  return true
end

-- surface filters like Factorio: type is a name or a list, force must match.
local function surface_of(entities, want_types)
  local s = C.surface{ entities = entities }
  function s.find_entities_filtered(f)
    if want_types then assert(type(f.type) == "table" and same(f.type, want_types)) end
    local types = f.type
    if type(types) == "string" then types = { types } end
    local out = {}
    for _, e in ipairs(s.entities) do
      local inside = e.position.x >= f.area[1].x and e.position.x < f.area[2].x
        and e.position.y >= f.area[1].y and e.position.y < f.area[2].y
      local type_ok = not types
      for _, t in ipairs(types or {}) do if t == e.type then type_ok = true end end
      if inside and type_ok and (not f.name or f.name == e.name) and f.force == e.force then
        out[#out + 1] = e
      end
      if f.limit and #out >= f.limit then break end
    end
    return out
  end
  return s
end

-- Chunk (0,0) is charted; (1,0) is not.
local function world(entities, want_types)
  local force = C.force{ charted = function(cx, cy) return cx == 0 and cy == 0 end }
  local enemy = { index = 2 }
  for _, e in ipairs(entities) do
    if e.enemy then e.force = enemy else e.force = force end
  end
  C.game({ C.player{ surface = surface_of(entities, want_types), force = force } })
end

local function machine(o, recipe, quality)
  local e = C.entity(o)
  if recipe then
    e.get_recipe = function() return { name = recipe }, { name = quality or "normal" } end
  elseif o.type == "furnace" then
    e.get_recipe = function() return nil end
  end
  return e
end

local function base()
  return {
    machine({ unit_number = 1, name = "assembling-machine-2", type = "assembling-machine", status = 1,
      position = { x = 2, y = 2 } }, "iron-gear-wheel"),
    machine({ unit_number = 2, name = "assembling-machine-2", type = "assembling-machine", status = 1,
      position = { x = 6, y = 2 } }, "iron-gear-wheel", "normal"),
    machine({ unit_number = 3, name = "assembling-machine-2", type = "assembling-machine", status = 4,
      position = { x = 10, y = 2 } }, "electronic-circuit", "rare"),
    machine({ unit_number = 4, name = "electric-mining-drill", type = "mining-drill", status = 2,
      position = { x = 14, y = 2 } }),
    machine({ unit_number = 5, name = "assembling-machine-2", type = "assembling-machine", status = 1,
      position = { x = 18, y = 2 }, enemy = true }, "iron-gear-wheel"),
    machine({ unit_number = 6, name = "stone-furnace", type = "furnace", status = 1,
      position = { x = 40, y = 2 } }, "iron-plate"),
  }
end

local function grouped() world(base(), TYPES) end

local function truncated()
  local list = {}
  for i = 0, 5000 do
    list[#list + 1] = C.entity{ unit_number = 100 + i, name = "inserter", type = "inserter", status = 1,
      position = { x = (i % 100) * 0.3 + 0.1, y = math.floor(i / 100) * 0.3 + 0.1 } }
  end
  world(list, TYPES)
end

return {
  ok_grouped = grouped,
  ok_recipes_quality = grouped,
  ok_uncharted = grouped,
  ok_truncated = truncated,
  ok_empty = function() world({}, TYPES) end,
  ok_named = function() world(base()) end,
  ok_nil_status = function()
    world({ C.entity{ unit_number = 1, name = "lab", type = "lab", position = { x = 2, y = 2 } } }, TYPES)
  end,
  ok_normal_is_healthy = function()
    world({
      C.entity{ unit_number = 1, name = "roboport", type = "roboport", status = 12, position = { x = 2, y = 2 } },
      C.entity{ unit_number = 2, name = "beacon", type = "beacon", status = 12, position = { x = 6, y = 2 } },
      C.entity{ unit_number = 3, name = "beacon", type = "beacon", status = 2, position = { x = 10, y = 2 } },
    }, TYPES)
  end,
  area_too_large = grouped,
  player_not_found = function() C.game({}) end,
}
