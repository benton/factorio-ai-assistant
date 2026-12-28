local C = require("common")
local function importing(rc, want)
  local cs = C.cursor(nil)
  cs.import_stack = function(s)
    assert(s == (want or "0eNqtest"))
    if rc == 0 then cs.valid_for_read, cs.is_blueprint = true, true end
    return rc
  end
  cs.get_blueprint_entity_count = function() return 2 end
  return cs
end
return {
  ok = function() C.game({ C.player{ cursor_stack = importing(0) } }) end,
  ok_remote_view = function()
    C.game({ C.player{ no_character = true, controller_type = defines.controllers.remote, cursor_stack = importing(0) } })
  end,
  ok_library = function()
    C.game({ C.player{ cursor_stack = importing(0, "BP:smelter") } }, {}, {
      C.record{ label = "Other", export = "BP:other" },
      C.record{ label = "Smelter", export = "BP:smelter", entities = { {}, {} } },
    })
  end,
  library_preview = function()
    C.game({ C.player{ cursor_stack = importing(0, "unused") } }, {}, { C.record{ preview = true } })
  end,
  cursor_busy = function() C.game({ C.player{ cursor_stack = C.cursor{ name = "iron-plate", count = 10 } } }) end,
  invalid_blueprint = function() C.game({ C.player{ cursor_stack = importing(1) } }) end,
}
