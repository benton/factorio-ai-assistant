-- Shared builders for inspect_entities / get_selected stubs.
local C = require("common")
local M = {}

-- inventory builds a LuaInventory; o.slots makes it a barred container.
function M.inventory(contents, o)
  o = o or {}
  local inv = C.inventory(contents)
  for i = 1, o.slots or 1 do inv[i] = true end
  if o.slots then
    inv.supports_bar = function() return true end
    inv.get_bar = function() return o.bar end
    inv.count_empty_stacks = function(include_bar, include_inactive)
      assert(include_bar == false and include_inactive == false, "count_empty_stacks must exclude bar-blocked slots")
      return o.free
    end
  else
    inv.supports_bar = function() return false end
  end
  return inv
end

-- entity fills every query method the mod may call with an empty answer.
-- o.invs is a list of {name, inventory}; o.nets maps wire connector id to a network.
function M.entity(o)
  local invs, nets = o.invs or {}, o.nets or {}
  local e = C.entity(o)
  e.get_fluid_contents = e.get_fluid_contents or function() return {} end
  e.get_max_inventory_index = function() return #invs end
  e.get_inventory = function(i) return invs[i] and invs[i][2] end
  e.get_inventory_name = function(i) return invs[i] and invs[i][1] end
  e.get_wire_connectors = function()
    local out = {}
    for id in pairs(nets) do out[id] = {} end
    return out
  end
  e.get_circuit_network = function(id)
    assert(id ~= defines.wire_connector_id.pole_copper and id ~= defines.wire_connector_id.power_switch_right_copper,
      "copper connector queried")
    return nets[id]
  end
  e.is_connected_to_electric_network = e.is_connected_to_electric_network or function() return false end
  return e
end

function M.machine(o, recipe, quality)
  local e = M.entity(o)
  e.get_recipe = function()
    if recipe then return { name = recipe }, { name = quality or "normal" } end
  end
  return e
end

function M.chest(o)
  o.invs = { { "chest", M.inventory({ ["iron-plate"] = 100 }, { slots = 16, bar = 5, free = 14 }) } }
  return M.entity(o)
end

-- world: chunk (0,0) is charted; chunk (1,0) is not (unless charted(cx, cy) says otherwise). Entities with .enemy belong to force 2.
function M.world(entities, player, charted)
  local force = C.force{ charted = charted or function(cx, cy) return cx == 0 and cy == 0 end }
  local enemy = { index = 2, name = "enemy" }
  for _, e in ipairs(entities) do
    if e.enemy then e.force = enemy else e.force = force end
  end
  local p = C.player{ surface = C.surface{ entities = entities }, force = force }
  for k, v in pairs(player or {}) do p[k] = v end
  p.position = p.position or { x = 3.5, y = 4.5 }
  C.game({ p })
  return p
end

return M
