-- list_trains and list_train_stops: read-only views of the force's rail network.
local args = require("fmcp.args")
local fail = require("fmcp.envelope").fail
local players = require("fmcp.players")
local view = require("fmcp.view")

local M = {}

M.TRAIN_DEFAULT, M.TRAIN_MAX = 20, 50
M.STOP_DEFAULT, M.STOP_MAX = 50, 100
M.MAX_RECORDS = 50
M.MAX_KEYS = 200
M.MAX_INCOMING = 20
M.NO_LIMIT = 4294967295 -- trains_limit when unset

local function limit_of(a, default, max)
  local n = args.number(a, "limit", default)
  if n < 1 or n > max then fail("bad_request", "limit must be 1.." .. max) end
  return math.floor(n)
end

local function stop_name(s)
  if s ~= nil and s.valid then return s.backer_name end
end

-- records returns the schedule's records (nil for a train without any) and the current index.
local function records(t)
  local sched = t.get_schedule()
  if sched == nil then return nil end
  local list = sched.get_records()
  if list == nil or #list == 0 then return nil end
  return list, sched.current
end

local function record_station(r)
  return r.station
end

-- matches reports whether the train serves the station: a schedule record or its current stop.
local function serves(t, list, station)
  if stop_name(t.station) == station then return true end
  for _, r in ipairs(list or {}) do
    if record_station(r) == station then return true end
  end
  return false
end

local function count(list)
  return #(list or {})
end

local function train(t, list, current)
  local out = {
    id = t.id,
    state = view.train_state_name(t.state),
    manual_mode = t.manual_mode and true or false,
    speed = t.speed or 0,
    station = stop_name(t.station),
    path_end_stop = stop_name(t.path_end_stop),
    locomotives = count(t.locomotives.front_movers) + count(t.locomotives.back_movers),
    cargo_wagons = count(t.cargo_wagons),
    fluid_wagons = count(t.fluid_wagons),
  }
  local pos = t.front_stock.position
  out.position = { x = pos.x, y = pos.y }
  if t.group and t.group ~= "" then out.group = t.group end
  if list then
    local stations = {}
    for i, r in ipairs(list) do
      if i > M.MAX_RECORDS then break end
      stations[i] = record_station(r) or "(rail)"
    end
    out.schedule = { stations = stations, current = current, truncated = #list > M.MAX_RECORDS or nil }
  end
  local cargo = view.item_counts(t.get_contents(), M.MAX_KEYS)
  if next(cargo) then out.cargo = cargo end
  local fluids = t.get_fluid_contents()
  if fluids and next(fluids) then out.fluids = fluids end
  return out
end

function M.list_trains(a)
  local p = players.get(a)
  local station = args.string(a, "station", true)
  local state = args.string(a, "state", true)
  local limit = limit_of(a, M.TRAIN_DEFAULT, M.TRAIN_MAX)
  local want
  if state ~= nil then
    want = defines.train_state[state]
    if want == nil then
      local names = {}
      for name in pairs(defines.train_state) do names[#names + 1] = name end
      table.sort(names)
      fail("bad_request", string.format("unknown state %q; use %s", state, table.concat(names, ", ")))
    end
  end
  local all = game.train_manager.get_trains{ surface = p.surface, force = p.force }
  table.sort(all, function(x, y) return x.id < y.id end)
  local out, truncated = {}, false
  for _, t in ipairs(all) do
    local list, current = records(t)
    if (want == nil or t.state == want) and (station == nil or serves(t, list, station)) then
      if #out >= limit then
        truncated = true
        break
      end
      out[#out + 1] = train(t, list, current)
    end
  end
  return { trains = out, truncated = truncated }
end

local function stop(s)
  local out = view.identity(s)
  out.backer_name = s.backer_name
  local tl = s.trains_limit
  if tl ~= nil and tl ~= M.NO_LIMIT then out.trains_limit = tl end
  out.trains_count = s.trains_count or 0
  local ids = {}
  for _, t in ipairs(s.get_train_stop_trains() or {}) do ids[#ids + 1] = t.id end
  table.sort(ids)
  local incoming = {}
  for i = 1, math.min(#ids, M.MAX_INCOMING) do incoming[i] = ids[i] end
  out.incoming = incoming
  local stopped = s.get_stopped_train()
  if stopped ~= nil then out.stopped_train = stopped.id end
  out.status = view.status_name(s)
  return out
end

function M.list_train_stops(a)
  local p = players.get(a)
  local name = args.string(a, "name", true)
  local limit = limit_of(a, M.STOP_DEFAULT, M.STOP_MAX)
  local all = game.train_manager.get_train_stops{ surface = p.surface, force = p.force, station_name = name }
  table.sort(all, function(x, y)
    if x.backer_name ~= y.backer_name then return x.backer_name < y.backer_name end
    return (x.unit_number or 0) < (y.unit_number or 0)
  end)
  local out, truncated = {}, false
  for i, s in ipairs(all) do
    if i > limit then
      truncated = true
      break
    end
    out[i] = stop(s)
  end
  return { stops = out, truncated = truncated }
end

return M
