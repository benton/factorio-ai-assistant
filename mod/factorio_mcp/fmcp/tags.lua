-- list_map_tags: the force's map tags (pins) on the player's surface.
local args = require("fmcp.args")
local players = require("fmcp.players")
local view = require("fmcp.view")

local M = {}

M.MAX_TAGS = 200
M.MAX_SIDE = 512

function M.list_map_tags(a)
  local p = players.get(a)
  local text = args.string(a, "text", true)
  local area = a.area ~= nil and args.area(a, "area") or nil
  if area then view.check_area(area, M.MAX_SIDE) end
  local want = text and string.lower(text)
  local all
  if area then
    all = p.force.find_chart_tags(p.surface, area)
  else
    all = p.force.find_chart_tags(p.surface)
  end
  table.sort(all, function(x, y) return x.tag_number < y.tag_number end)
  local out, truncated = {}, false
  for _, t in ipairs(all) do
    local label = t.text or ""
    -- Plain find: the filter is text, not a Lua pattern.
    if want == nil or string.find(string.lower(label), want, 1, true) then
      if #out >= M.MAX_TAGS then
        truncated = true
        break
      end
      local tag = { tag_number = t.tag_number, position = { x = t.position.x, y = t.position.y } }
      if label ~= "" then tag.text = label end
      if t.icon then tag.icon = view.signal_key(t.icon) end
      if t.last_user and t.last_user.name then tag.last_user = t.last_user.name end
      out[#out + 1] = tag
    end
  end
  return { tags = out, truncated = truncated }
end

return M
