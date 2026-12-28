local I = require("inspect_common")

local function inserter()
  return I.entity({ unit_number = 1, name = "inserter", type = "inserter", status = 1, position = { x = 3.5, y = 4.5 } })
end
local function chest()
  return I.chest({ unit_number = 2, name = "iron-chest", type = "container", position = { x = 6.5, y = 4.5 } })
end

return {
  ok_selected_and_opened = function()
    I.world({ inserter(), chest() }, { selected = nil, opened_gui_type = defines.gui_type.entity })
    local p = game.get_player(1)
    p.selected, p.opened = p.surface.entities[1], p.surface.entities[2]
  end,
  ok_nothing = function() I.world({}) end,
  ok_opened_gui_not_entity = function()
    I.world({ chest() }, { opened_gui_type = 5 })
    local p = game.get_player(1)
    p.opened = p.surface.entities[1]
  end,
}
