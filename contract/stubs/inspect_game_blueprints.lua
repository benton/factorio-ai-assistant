local C = require("common")

local function ents3()
  return {
    { entity_number = 1, name = "assembling-machine-1", position = { x = 0.5, y = 0.5 }, recipe = "iron-gear-wheel" },
    { entity_number = 2, name = "assembling-machine-1", position = { x = 3.5, y = 0.5 } },
    { entity_number = 3, name = "transport-belt", position = { x = 0.5, y = 2.5 } },
  }
end

local function protos()
  prototypes = { entity = {
    ["assembling-machine-1"] = { collision_box = { left_top = { x = -1.2, y = -1.2 }, right_bottom = { x = 1.2, y = 1.2 } } },
    ["transport-belt"] = { collision_box = { left_top = { x = -0.4, y = -0.4 }, right_bottom = { x = 0.4, y = 0.4 } } },
  } }
end

local function rich()
  return C.record{ label = "Gears", description = "Gear line", export = "BP:gears", entities = ents3(),
    tiles = { { name = "stone-path", position = { x = 0, y = 0 } }, { name = "stone-path", position = { x = 1, y = 0 } } },
    cost = { { name = "assembling-machine-1", count = 2, quality = "normal" }, { name = "transport-belt", count = 1, quality = "uncommon" } },
    snap = { x = 4, y = 4 }, absolute = true }
end

return {
  ok_summary = function()
    protos()
    C.game({}, {}, { rich() })
  end,
  ok_full_paged = function()
    protos()
    C.game({}, {}, { C.record{ label = "Gears", export = "BP:gears", entities = ents3() } })
  end,
  ok_book_expands = function()
    protos()
    C.game({}, {}, {
      C.record{ export = "BP:zero" },
      C.record{ type = "blueprint-book", label = "Pack", export = "BOOK:pack", contents = {
        [1] = C.record{ label = "One", export = "BP:one", entities = { { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 } } } },
        [2] = C.record{ type = "blueprint-book", label = "Sub", export = "BOOK:sub", contents = {
          [2] = C.record{ label = "Two", export = "BP:two", entities = { { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 } } } },
        } },
      } },
    })
  end,
  ok_book_truncated = function()
    protos()
    local pack = {}
    for i = 1, 21 do pack[i] = C.record{ label = "B" .. i, export = "BP:b" .. i } end
    C.game({}, {}, { C.record{ type = "blueprint-book", label = "Pack", export = "BOOK:pack", contents = pack } })
  end,
  too_many = function() protos(); C.game({}, {}, {}) end,
  ok_mixed_errors = function()
    protos()
    C.game({}, {}, {
      C.record{ type = "blueprint-book", label = "Mixed", export = "BOOK:mixed", contents = {
        [1] = C.record{ label = "Real", export = "BP:real", entities = { { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 } } } },
        [2] = C.record{ label = "Hidden", preview = true },
        [3] = C.record{ type = "upgrade-planner", label = "Upgrade", export = "UP:belts" },
      } },
    })
  end,
  ok_known_unchanged = function()
    protos()
    C.game({}, {}, {
      C.record{ label = "Gears", export = "BP:gears", entities = ents3() },
      C.record{ label = "Belt", export = "BP:belt", entities = { { entity_number = 1, name = "transport-belt", position = { x = 0.5, y = 0.5 } } } },
    })
  end,
}
