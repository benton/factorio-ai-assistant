local C = require("common")
local function holding(o)
  local cs = C.cursor(o.item)
  if o.blueprint then
    cs.valid_for_read, cs.name, cs.is_blueprint = true, "blueprint", true
    cs.export_stack = function() return o.blueprint end
  end
  if o.book then
    cs.valid_for_read, cs.name, cs.is_blueprint, cs.is_blueprint_book = true, "blueprint-book", false, true
    cs.export_stack = function() return o.book end
  end
  return cs
end
return {
  ok_library = function()
    C.game({ C.player{} }, {}, {
      C.record{ label = "Other", export = "BP:other" },
      C.record{ label = "Smelter", export = "BP:smelter", entities = { {}, {} } },
    })
  end,
  library_no_player = function()
    C.game({}, {}, { C.record{ label = "Other", export = "BP:other" },
      C.record{ label = "Smelter", export = "BP:smelter", entities = { {}, {} } } })
  end,
  library_preview = function() C.game({ C.player{} }, {}, { C.record{ preview = true } }) end,
  ok_library_book = function()
    C.game({ C.player{} }, {}, { C.record{ type = "blueprint-book", label = "B", export = "BOOK:pack", contents = {} } })
  end,
  library_planner = function() C.game({ C.player{} }, {}, { C.record{ type = "deconstruction-planner", label = "D" } }) end,
  ok_cursor_book = function() C.game({ C.player{ cursor_stack = holding{ book = "0eNqbook" } } }) end,
  ok_cursor_record = function()
    local p = C.player{}
    p.cursor_record = C.record{ label = "Held", export = "BP:held" }
    C.game({ p })
  end,
  cursor_record_preview = function()
    local p = C.player{}
    p.cursor_record = C.record{ preview = true }
    C.game({ p })
  end,
  too_large = function() C.game({ C.player{} }, {}, { C.record{ export = string.rep("x", 1048577) } }) end,
  ok_cursor = function() C.game({ C.player{ cursor_stack = holding{ blueprint = "0eNqcursor" } } }) end,
  cursor_empty = function() C.game({ C.player{} }) end,
  cursor_not_blueprint = function()
    C.game({ C.player{ cursor_stack = holding{ item = { name = "iron-plate", count = 5 } } } })
  end,
  both_sources = function() C.game({ C.player{} }, {}, { C.record{ export = "BP:x" } }) end,
}
