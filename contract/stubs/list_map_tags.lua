local C = require("common")

local function tag(n, o)
  o = o or {}
  o.tag_number = n
  o.position = o.position or { x = n, y = n }
  o.text = o.text or ""
  return o
end

local function inside(pos, a)
  return pos.x >= a.left_top.x and pos.x < a.right_bottom.x and pos.y >= a.left_top.y and pos.y < a.right_bottom.y
end

-- world installs a player whose force is asked for tags on the player's surface;
-- the area is passed through only when want_area says the request carries one.
local function world(tags, want_area)
  local surface = C.surface{}
  local force = C.force{}
  force.find_chart_tags = function(s, area)
    assert(s == surface, "tags must be asked for the player's surface")
    assert((area ~= nil) == (want_area or false), "area must be passed through only when given")
    if area == nil then return tags end
    local out = {}
    for _, t in ipairs(tags) do
      if inside(t.position, area) then out[#out + 1] = t end
    end
    return out
  end
  C.game({ C.player{ surface = surface, force = force } })
end

-- Unsorted on purpose: the mod orders by tag number.
local function named()
  return {
    tag(2, { text = "Iron Mine", icon = { type = "item", name = "iron-ore" }, last_user = { name = "alice" } }),
    tag(1, { icon = { type = "virtual", name = "signal-A" } }),
    tag(3, { text = "Smelter (north)", position = { x = 50, y = 50 } }),
  }
end

return {
  ok_all = function() world({ named()[1], named()[2] }) end,
  ok_text_filter = function() world(named()) end,
  ok_text_paren = function() world(named()) end,
  ok_area = function() world(named(), true) end,
  ok_truncated = function()
    local tags = {}
    for i = 201, 1, -1 do tags[#tags + 1] = tag(i) end
    world(tags)
  end,
  ok_none = function() world({}) end,
  area_too_large = function() world({}, true) end,
  bad_area_empty = function() world({}, true) end,
}
