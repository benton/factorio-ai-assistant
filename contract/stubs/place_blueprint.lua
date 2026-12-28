local C = require("common")
-- world: player (admin or named), a blueprint stack whose build_blueprint asserts
-- the call and returns the given ghosts.
local function setup(o)
  return function()
    prototypes = { entity = { ["transport-belt"] = { tile_width = 1, tile_height = 1 } } }
    local p = C.player{ surface = { name = "nauvis" } }
    p.admin, p.name = o.admin, o.name
    C.game({ p }, {}, o.library and o.library() or {})
    game.create_inventory = function(n)
      local stack = {}
      stack.set_stack = function(s) assert(s.name == "blueprint") end
      stack.set_blueprint_entities = function(e) stack.entities = e end
      C.stack_importing({ ["BP:smelter"] = {
        { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 } },
        { entity_number = 2, name = "transport-belt", position = { x = 1.5, y = 0.5 } } } }, stack)
      stack.build_blueprint = function(b)
        assert(not o.never, "build_blueprint must not run")
        if o.library then
          assert(stack.imported == "BP:smelter" and b.direction == (o.direction or 0), "library import/direction")
        end
        assert(stack.blueprint_absolute_snapping == true)
        assert(stack.blueprint_snap_to_grid[1] == 1 and stack.blueprint_snap_to_grid[2] == 1)
        assert(b.build_mode == defines.build_mode.forced and b.by_player == p and b.force == p.force)
        assert(b.position.x == o.build_at.x and b.position.y == o.build_at.y,
          "built at " .. b.position.x .. "," .. b.position.y)
        if o.check then o.check(stack.entities) end
        local out = {}
        for i, g in ipairs(o.ghosts or {}) do
          out[i] = { valid = g[4] ~= "invalid", type = g[4] == "tile" and "tile-ghost" or "entity-ghost",
                     ghost_name = g[1], position = { x = g[2], y = g[3] } }
        end
        return out
      end
      return { [1] = stack, destroy = function() end }
    end
  end
end
local belt = function(x) return { entity_number = 1, name = "transport-belt", position = { x = x, y = 0.5 } } end
local function library()
  return {
    C.record{ type = "blueprint-book", label = "Pack", export = "BOOK:pack", contents = {} },
    C.record{ label = "Smelter", export = "BP:smelter", entities = { belt(0.5), belt(1.5) } },
    C.record{ label = "Huge", export = "BP:huge", count = 5001 },
  }
end
local cases = {
  ok = setup{ admin = true, name = "jolly", build_at = { x = -232, y = -599 },
    ghosts = { { "transport-belt", -231.5, -598.5 }, { "transport-belt", -230.5, -598.5 } } },
  ok_rotated_skipped = setup{ admin = false, name = "jolly", build_at = { x = 10, y = 20 },
    check = function(e)
      assert(e[1].direction == 4 and e[1].position.x == -0.5 and e[1].position.y == 0.5)
      assert(e[2].position.x == -0.5 and e[2].position.y == 1.5)
    end,
    ghosts = { { "transport-belt", 9.5, 20.5 } } },
  ok_string = setup{ admin = true, name = "jolly", build_at = { x = -232, y = -599 }, library = library,
    ghosts = { { "transport-belt", -231.5, -598.5 }, { "transport-belt", -230.5, -598.5 } } },
  invalid_string = setup{ admin = true, name = "jolly", build_at = { x = 0, y = 0 }, never = true },
  ok_library = setup{ admin = true, name = "jolly", build_at = { x = -232, y = -599 }, library = library,
    ghosts = { { "transport-belt", -231.5, -598.5 }, { "transport-belt", -230.5, -598.5 } } },
  ok_library_rotated = setup{ admin = false, name = "jolly", build_at = { x = 9, y = 20 }, library = library, direction = 4,
    ghosts = { { "transport-belt", 9.5, 20.5 } } },
  ok_library_rotated_south = setup{ admin = false, name = "jolly", build_at = { x = 9, y = 19 }, library = library, direction = 8,
    ghosts = { { "transport-belt", 9.5, 20.5 } } },
  ok_library_rotated_west = setup{ admin = false, name = "jolly", build_at = { x = 10, y = 19 }, library = library, direction = 12,
    ghosts = { { "transport-belt", 9.5, 20.5 } } },
  ok_library_tiles = setup{ admin = true, name = "jolly", build_at = { x = -232, y = -599 }, library = library,
    ghosts = { { "transport-belt", -231.5, -598.5 }, { "transport-belt", -230.5, -598.5 },
               { "stone-path", -232, -599, "tile" }, { "stone-path", -231, -599, "tile" }, { "inserter", 0, 0, "invalid" } } },
  library_changed = setup{ admin = true, name = "jolly", build_at = { x = 0, y = 0 }, library = library, never = true },
  library_not_blueprint = setup{ admin = true, name = "jolly", build_at = { x = 0, y = 0 }, library = library, never = true },
  library_too_many = setup{ admin = true, name = "jolly", build_at = { x = 0, y = 0 }, library = library, never = true },
  library_and_entities = setup{ admin = true, name = "jolly", build_at = { x = 0, y = 0 }, library = library, never = true },
  not_allowed = setup{ admin = false, name = "bob", build_at = { x = 0, y = 0 } },
  bad_direction = setup{ admin = true, name = "jolly", build_at = { x = 0, y = 0 } },
}

return cases
