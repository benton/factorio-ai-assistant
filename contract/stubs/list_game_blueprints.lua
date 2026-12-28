local C = require("common")

local function tree()
  C.game({}, {}, {
    C.record{ label = "Smelter", description = "Iron smelting column", export = "BP:smelter",
      entities = { { entity_number = 1, name = "stone-furnace" }, { entity_number = 2, name = "inserter" } } },
    C.record{ type = "blueprint-book", label = "Rails", export = "BOOK:rails", contents = {
      [1] = C.record{ label = "Straight", description = string.rep("x", 250), export = "BP:straight",
        entities = { { entity_number = 1, name = "straight-rail" } } },
      [2] = C.record{ type = "deconstruction-planner", label = "Trees", export = "DP:trees" },
    } },
  })
end

local function nested()
  C.game({}, {}, {
    C.record{ type = "blueprint-book", label = "Outer", export = "BOOK:outer", contents = {
      [1] = C.record{ type = "blueprint-book", label = "Inner", export = "BOOK:inner", contents = {
        [1] = C.record{ label = "Deep", export = "BP:deep", entities = { { entity_number = 1, name = "pipe" } } },
      } },
      [2] = C.record{ label = "Top", export = "BP:top", entities = { { entity_number = 1, name = "pipe" } } },
    } },
  })
end

return {
  ok_tree = tree,
  ok_known_unchanged = tree,
  ok_subtree_depth = nested,
  ok_known_depth_cut = nested,
  ok_known_expand_book = nested,
  ok_known_complete_subtree = nested,
  ok_known_root_complete = nested,
  ok_empty = function() C.game({}, {}, {}) end,
  ok_sparse_book = function()
    C.game({}, {}, {
      C.record{ type = "blueprint-book", label = "Sparse", export = "BOOK:sparse", contents = {
        [1] = C.record{ label = "A", export = "BP:a" },
        [3] = C.record{ label = "C", export = "BP:c" },
      } },
    })
  end,
  ok_truncated = function()
    local bps = {}
    for i = 1, 501 do bps[i] = C.record{ preview = true } end
    C.game({}, {}, bps)
  end,
  record_not_found = function() C.game({}, {}, { C.record{ export = "BP:one" } }) end,
}
