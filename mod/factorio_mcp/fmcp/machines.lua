local args = require("fmcp.args")
local players = require("fmcp.players")
local view = require("fmcp.view")

local M = {}

M.MAX_SIDE = 512
M.SCAN_CAP = 5000
M.EXAMPLES = 3

M.TYPES = { "assembling-machine", "furnace", "rocket-silo", "lab", "mining-drill", "inserter", "boiler",
  "generator", "burner-generator", "reactor", "pump", "offshore-pump", "beacon", "roboport", "radar",
  "agricultural-tower", "asteroid-collector", "fusion-reactor", "fusion-generator" }

-- Only these types have a recipe to report.
local RECIPE_TYPES = { ["assembling-machine"] = true, furnace = true, ["rocket-silo"] = true }

function M.machine_status(a)
  local p = players.get(a)
  local area = args.area(a, "area")
  local name = args.string(a, "name", true)
  local etype = args.string(a, "type", true)
  view.check_area(area, M.MAX_SIDE)
  local filter = { force = p.force, name = name, type = etype }
  if name == nil and etype == nil then filter.type = M.TYPES end
  local list, truncated, uncharted = view.scan(p, area, filter, M.SCAN_CAP)
  local counts, examples, recipes = {}, {}, {}
  for _, e in ipairs(list) do
    local status = view.status_name(e) or "unknown"
    counts[e.name] = counts[e.name] or {}
    counts[e.name][status] = (counts[e.name][status] or 0) + 1
    -- working and normal (beacons, roboports) are healthy: no examples.
    if status ~= "working" and status ~= "normal" then
      examples[e.name] = examples[e.name] or {}
      local ex = examples[e.name][status] or {}
      examples[e.name][status] = ex
      if #ex < M.EXAMPLES then ex[#ex + 1] = { x = e.position.x, y = e.position.y } end
    end
    if RECIPE_TYPES[e.type] then
      local recipe, quality = e.get_recipe()
      if recipe ~= nil then
        recipes[e.name] = recipes[e.name] or {}
        local key = view.item_key(view.id_name(recipe), view.id_name(quality))
        recipes[e.name][key] = (recipes[e.name][key] or 0) + 1
      end
    end
  end
  local out = { counts = counts, scanned = #list, truncated = truncated, uncharted = uncharted }
  if next(examples) then out.examples = examples end
  if next(recipes) then out.recipes = recipes end
  return out
end

return M
