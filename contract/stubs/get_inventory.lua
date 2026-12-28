local C = require("common")
return {
  ok = function()
    C.game({ C.player{ items = { ["iron-plate"] = 50, ["transport-belt"] = 100 },
                       cursor_stack = C.cursor{ name = "iron-gear-wheel", count = 5 } } })
  end,
  no_character = function() C.game({ C.player{ no_character = true } }) end,
  internal = function() C.game({ C.player{ get_inventory = function() error("boom") end } }) end,
}
