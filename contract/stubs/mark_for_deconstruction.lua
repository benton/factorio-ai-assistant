local C = require("common")
-- world: entities on the player's surface, found by name and position, with deconstruction state.
local function setup(admin, name)
  return function()
    local mine, theirs = { name = "player" }, { name = "enemy" }
    local world = {}
    local surface = { name = "vulcanus", find_entity = function(n, pos)
      local e = world[n .. "@" .. pos.x .. "," .. pos.y]
      return e
    end }
    local p = C.player{ force = mine, surface = surface }
    p.admin, p.name = admin, name
    C.game({ p })
    local function put(n, x, y, force, marked, minable)
      local e = { valid = true, force = force, minable = minable ~= false, marked = marked or false }
      e.to_be_deconstructed = function() return e.marked end
      e.order_deconstruction = function(f, by)
        assert(f == mine and by == p)
        e.marked = true
        return true
      end
      e.cancel_deconstruction = function(f, by)
        assert(f == mine and by == p)
        e.marked = false
      end
      world[n .. "@" .. x .. "," .. y] = e
    end
    put("assembling-machine-2", 1.5, 1.5, mine)
    put("assembling-machine-2", 5.5, 1.5, theirs)
    put("assembling-machine-2", 13.5, 1.5, mine, true)
    put("character", 20, 20, mine, false, false)
  end
end
return {
  ok = setup(true, "jolly"),
  not_allowed = setup(false, "bob"),
  too_many = setup(true, "jolly"),
}
