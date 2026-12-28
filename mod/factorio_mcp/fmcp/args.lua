-- Argument validation for remote functions. Failures raise bad_request.
local envelope = require("fmcp.envelope")
local fail = envelope.fail

local M = {}

function M.number(args, key, default)
  local v = args[key]
  if v == nil then
    if default == nil then fail("bad_request", key .. " is required") end
    return default
  end
  if type(v) ~= "number" then fail("bad_request", key .. " must be a number") end
  return v
end

function M.string(args, key, optional)
  local v = args[key]
  if v == nil and optional then return nil end
  if type(v) ~= "string" then fail("bad_request", key .. " must be a string") end
  return v
end

-- MAP_LIMIT is Factorio's largest map half-size in tiles.
M.MAP_LIMIT = 2000000

function M.position(v, key)
  if type(v) ~= "table" or type(v.x) ~= "number" or type(v.y) ~= "number" then
    fail("bad_request", key .. " must be {x, y}")
  end
  -- v ~= v catches NaN; the bound also keeps chunk loops small and exact.
  if v.x ~= v.x or v.y ~= v.y or math.abs(v.x) > M.MAP_LIMIT or math.abs(v.y) > M.MAP_LIMIT then
    fail("bad_request", key .. " must be within " .. M.MAP_LIMIT .. " tiles of the map centre")
  end
  return { x = v.x, y = v.y }
end

function M.area(args, key)
  local v = args[key]
  if v == nil then fail("bad_request", key .. " is required") end
  if type(v) ~= "table" then fail("bad_request", key .. " must be {left_top, right_bottom}") end
  return { left_top = M.position(v.left_top, key .. ".left_top"),
           right_bottom = M.position(v.right_bottom, key .. ".right_bottom") }
end

-- limit returns the list cap: default 200, max 1000.
function M.limit(args)
  local n = M.number(args, "limit", 200)
  if n < 1 or n > 1000 then fail("bad_request", "limit must be 1..1000") end
  return math.floor(n)
end

function M.list(args, key)
  local v = args[key]
  if type(v) ~= "table" then fail("bad_request", key .. " must be a list") end
  return v
end

return M
