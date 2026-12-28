-- Deconstruction: mark the player's own entities for their bots to remove,
-- the scripted equivalent of the deconstruction planner, and cancel it.
local args = require("fmcp.args")
local players = require("fmcp.players")
local placement = require("fmcp.placement")
local fail = require("fmcp.envelope").fail

local M = {}

M.MAX_TARGETS = 1000

-- targets validates [{name, position}] naming entities on the player's surface.
local function targets(a)
  local list = args.list(a, "entities")
  if #list == 0 or #list > M.MAX_TARGETS then
    fail("bad_request", "entities must hold 1.." .. M.MAX_TARGETS .. " targets")
  end
  local out = {}
  for i, t in ipairs(list) do
    if type(t) ~= "table" or type(t.name) ~= "string" then
      fail("bad_request", "entities[" .. (i - 1) .. "].name must be a string")
    end
    out[i] = { name = t.name, position = args.position(t.position, "entities[" .. (i - 1) .. "].position") }
  end
  return out
end

-- each resolves every target with surface.find_entity (unit numbers only find
-- entities flagged get-by-unit-number), calls fn(e) on the player's force's
-- entities and collects {index, reason} for the rest.
local function each(p, list, fn)
  local done, skipped = 0, {}
  for i, t in ipairs(list) do
    local e = p.surface.find_entity(t.name, t.position)
    local reason
    if not (e and e.valid) then
      reason = "not_found"
    elseif e.force ~= p.force then
      reason = "other_force"
    else
      reason = fn(e)
    end
    if reason then skipped[#skipped + 1] = { index = i - 1, reason = reason } else done = done + 1 end
  end
  return done, skipped
end

function M.mark_for_deconstruction(a)
  local p = players.get(a)
  placement.check_allowed(p, a, "change the map")
  local marked, skipped = each(p, targets(a), function(e)
    if e.to_be_deconstructed() then return "already_marked" end
    if not e.minable then return "not_minable" end
    if not e.order_deconstruction(p.force, p) then return "not_minable" end
  end)
  return { marked = marked, skipped = skipped }
end

function M.cancel_deconstruction(a)
  local p = players.get(a)
  placement.check_allowed(p, a, "change the map")
  local cancelled, skipped = each(p, targets(a), function(e)
    if not e.to_be_deconstructed() then return "not_marked" end
    e.cancel_deconstruction(p.force, p)
  end)
  return { cancelled = cancelled, skipped = skipped }
end

return M
