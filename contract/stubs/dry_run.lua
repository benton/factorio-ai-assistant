local C = require("common")
local function setup(belts, blocked, library)
  return function()
    prototypes = { entity = { ["transport-belt"] = { items_to_place_this = { { name = "transport-belt", count = 1 } } } } }
    local surface = {
      get_tile = function(x, y) return { valid = true, name = "grass-1" } end,
      can_place_entity = function(o)
        assert(o.build_check_type == defines.build_check_type.manual)
        return not (blocked and o.position.x == blocked.x and o.position.y == blocked.y)
      end,
    }
    local bps = {}
    if library then
      bps[1] = C.record{ label = "Belts", export = "BP:belts", entities = {
        { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 }, direction = 4 },
        { entity_number = 2, name = "transport-belt", position = { x = 1.5, y = 0.5 } } } }
      bps[2] = C.record{ label = "Huge", export = "BP:huge", count = 5001 }
      bps[3] = C.record{ label = "Mixed", export = "BP:mixed", entities = {
        { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 } },
        { entity_number = 2, name = "transport-belt", position = { x = 1.5, y = 0.5 } },
        { entity_number = 3, name = "laser-turret", position = { x = 3, y = 3 } },
        { entity_number = 4, name = "laser-turret", position = { x = 6, y = 3 } } } }
      bps[4] = C.record{ label = "Hidden", preview = true }
    end
    C.game({ C.player{ surface = surface, items = { ["transport-belt"] = belts } } }, {}, bps)
    game.create_inventory = function()
      return { [1] = C.stack_importing({ ["BP:belts"] = {
        { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 }, direction = 4 },
        { entity_number = 2, name = "transport-belt", position = { x = 1.5, y = 0.5 } } } }), destroy = function() end }
    end
  end
end
return {
  ok_library = setup(100, nil, true),
  ok_string = setup(100),
  library_too_many = setup(100, nil, true),
  ok_library_unplaceable = setup(1, { x = 101.5, y = -39.5 }, true),
  record_changed = setup(100, nil, true),
  record_preview = setup(100, nil, true),
  ok_all_placeable = setup(100),
  collision = setup(100, { x = 101.5, y = -39.5 }),
  unknown_entity = setup(100),
  missing_items = setup(1),
}
