-- Chat mode (v2): players' chat lines are kept in a ring buffer for the Go
-- server to poll; say prints the bot's replies.
local args = require("fmcp.args")
local players = require("fmcp.players")
local fail = require("fmcp.envelope").fail

local M = {}

M.RING = 100
M.COLOR = { r = 0.85, g = 0.55, b = 0.95 }

local function ring()
  storage.fmcp_chat = storage.fmcp_chat or { next_id = 1, messages = {} }
  return storage.fmcp_chat
end

-- on_console_chat records lines typed by players; server console lines have no player.
function M.on_console_chat(event)
  if not event.player_index then return end
  local p = game.get_player(event.player_index)
  if not p then return end
  local r = ring()
  local msgs = r.messages
  msgs[#msgs + 1] = { id = r.next_id, tick = game.tick, player_index = p.index,
                      player_name = p.name, admin = p.admin, message = event.message }
  r.next_id = r.next_id + 1
  while #msgs > M.RING do table.remove(msgs, 1) end
end

function M.poll_chat(a)
  local since = args.number(a, "since_id", 0)
  local limit = args.limit(a)
  local r = ring()
  local out = {}
  for _, m in ipairs(r.messages) do
    if m.id > since then
      out[#out + 1] = m
      if #out >= limit then break end
    end
  end
  local online = {}
  for _, p in pairs(game.connected_players) do online[#online + 1] = p.name end
  return { last_id = r.next_id - 1, messages = out, players_online = online }
end

function M.say(a)
  local text = args.string(a, "text")
  if text == "" then fail("bad_request", "text must not be empty") end
  local name = args.string(a, "name")
  local line = "[" .. name .. "] " .. text
  if a.player_index ~= nil then
    players.get(a).print(line, { color = M.COLOR, sound = defines.print_sound.never })
  else
    game.print(line, { color = M.COLOR })
  end
  return {}
end

return M
