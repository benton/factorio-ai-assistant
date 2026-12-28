-- trace_circuit_network: follow one red or green circuit network from an entity.
local args = require("fmcp.args")
local fail = require("fmcp.envelope").fail
local players = require("fmcp.players")
local view = require("fmcp.view")

local M = {}

M.MAX_MEMBERS = 300
M.MAX_WALK = 5000
M.MAX_SIGNALS = 200

local KINDS = { circuit = true, combinator_input = true, combinator_output = true }

local function is_combinator(etype)
  return view.circuit_connectors(etype)[1].name:find("^combinator") ~= nil
end

-- connector_name names a connector from its owner's type and its id. Ids repeat
-- across kinds (a combinator's input shares circuit_red's id), so the owner's
-- type decides which list the id is read from.
local function connector_name(owner, id)
  for _, c in ipairs(view.circuit_connectors(owner.type)) do
    if c.id == id then return c.name end
  end
  return "connector_" .. tostring(id)
end

local function key(c)
  local o = c.owner
  local pos = o.position
  return (o.unit_number or (o.name .. "@" .. pos.x .. "," .. pos.y)) .. "/" .. c.wire_connector_id
end

local function start_of(p, a)
  local wire = args.string(a, "wire")
  if wire ~= "red" and wire ~= "green" then fail("bad_request", 'wire must be "red" or "green"') end
  local kind = args.string(a, "connector", true)
  if kind ~= nil and not KINDS[kind] then
    fail("bad_request", "connector must be circuit, combinator_input or combinator_output")
  end
  local ent = a.entity
  if type(ent) ~= "table" then fail("bad_request", "entity must be {name, position}") end
  local t = { name = args.string(ent, "name"), position = args.position(ent.position, "entity.position") }
  local e, code = view.resolve(p, t)
  if not e then
    if code == "not_found" then
      fail("bad_request", string.format("no %s at %g,%g", t.name, t.position.x, t.position.y))
    end
    fail("bad_request", "entity is in a chunk the player's force has not charted")
  end
  if not view.own(p, e) then fail("bad_request", "entity belongs to another force") end
  kind = kind or (is_combinator(e.type) and "combinator_output" or "circuit")
  local want = kind .. "_" .. wire
  local id
  for _, c in ipairs(view.circuit_connectors(e.type)) do
    if c.name == want then id = c.id end
  end
  if not id then fail("bad_request", string.format("%s has no %s connector", e.name, want)) end
  -- nil when the entity was never wired (live: an unwired chest has no connector).
  return e, id, e.get_wire_connector(id, false)
end

function M.trace_circuit_network(a)
  local p = players.get(a)
  local e, id, start = start_of(p, a)
  if not start then
    local m = view.identity(e)
    m.connector = connector_name(e, id)
    return { signals = {}, members = { m }, truncated = false }
  end
  local queue, head, seen, visited = { start }, 1, { [key(start)] = true }, 1
  local members, hidden, truncated = {}, 0, false
  while head <= #queue do
    local c = queue[head]
    head = head + 1
    local owner = c.owner
    if view.visible(p, owner) and view.own(p, owner) then
      if #members >= M.MAX_MEMBERS then
        truncated = true
        break
      end
      local m = view.identity(owner)
      m.connector = connector_name(owner, c.wire_connector_id)
      members[#members + 1] = m
    else
      -- Walked through, never described: it is not the player's to see.
      hidden = hidden + 1
    end
    for _, conn in ipairs(c.connections or {}) do
      local t = conn.target
      if t and t.owner and t.owner.valid and t.wire_type ~= defines.wire_type.copper then
        local k = key(t)
        if not seen[k] then
          if visited >= M.MAX_WALK then
            truncated = true
          else
            seen[k] = true
            visited = visited + 1
            queue[#queue + 1] = t
          end
        end
      end
    end
  end
  local out = { signals = {}, members = members, truncated = truncated }
  local net = e.get_circuit_network(id)
  if net then
    out.network_id = net.network_id
    local signals, cut = view.signals(net.signals, M.MAX_SIGNALS)
    out.signals = signals
    if cut then out.truncated = true end
  end
  if hidden > 0 then out.hidden = hidden end
  return out
end

return M
