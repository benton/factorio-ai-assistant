local C = require("common")
-- Chunk (0,0) is charted; chunk (1,0) is not and holds a furnace the player must not see.
local world = {
  { unit_number = 11, name = "transport-belt", type = "transport-belt", position = { x = 0.5, y = 0.5 }, direction = 4 },
  { unit_number = 12, name = "transport-belt", type = "transport-belt", position = { x = 1.5, y = 0.5 }, direction = 4 },
  { unit_number = 20, name = "stone-furnace", type = "furnace", position = { x = 5, y = 5 }, direction = 0 },
  { unit_number = 30, name = "stone-furnace", type = "furnace", position = { x = 35, y = 5 }, direction = 0 },
}
local function inside(p, a)
  return p.x >= a[1].x and p.x < a[2].x and p.y >= a[1].y and p.y < a[2].y
end
local function setup()
  local surface = { name = "nauvis", find_entities_filtered = function(f)
    local out = {}
    for _, e in ipairs(world) do
      if inside(e.position, f.area) and (not f.name or f.name == e.name) and (not f.type or f.type == e.type) then
        out[#out + 1] = e
      end
      if f.limit and #out >= f.limit then break end
    end
    return out
  end }
  local force = { is_chunk_charted = function(s, c)
    assert(s == surface)
    return c.x == 0 and c.y == 0
  end }
  C.game({ C.player{ surface = surface, force = force } })
end
return { ok_filtered = setup, ok_truncated = setup, ok_uncharted = setup, area_too_large = setup, bad_request = setup, out_of_bounds = setup }
