local C = require("common")
local function setup()
  local p = C.player{}
  p.admin, p.name = true, "jolly"
  C.game({ p })
  local function ghost(t) local g = { valid = true, type = t or "entity-ghost" }; g.destroy = function() g.valid = false end; return g end
  storage.fmcp_placements = { [3] = { player_index = 1, ghosts = { ghost(), ghost(), { valid = false }, { valid = true, type = "inserter" } } },
    [4] = { player_index = 1, ghosts = { ghost(), ghost("tile-ghost"), ghost("tile-ghost"), { valid = false, type = "tile-ghost" } } } }
end
return { ok = setup, ok_tiles = setup, unknown_placement = setup }
