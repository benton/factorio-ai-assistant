local C = require("common")
-- Cases return {setup, after}: after runs once control.lua is loaded and fires chat events.
local function players()
  local jolly = C.player{ index = 1 }; jolly.name, jolly.admin = "jolly", true
  local bob = C.player{ index = 2 }; bob.name, bob.admin = "bob", false
  C.game({ jolly, bob })
  game.connected_players = { jolly, bob }
  game.tick = 0
end
local function chat(tick, idx, msg)
  game.tick = tick
  __events[defines.events.on_console_chat]{ player_index = idx, message = msg }
end
return {
  ok = { setup = players, after = function()
    chat(540, 1, "first")
    chat(570, nil, "from the server console: ignored")
    chat(600, 1, "Claude, how is my power?")
    chat(660, 2, "hi all")
  end },
  ok_empty = players,
  ok_ring_trimmed = { setup = players, after = function()
    for i = 1, 105 do chat(i, 1, "m" .. i) end
  end },
}
