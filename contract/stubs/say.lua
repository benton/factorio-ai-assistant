local C = require("common")
local function setup()
  local p = C.player{}
  p.print = function(text, opts)
    assert(text == "[Claude] Power is fine.", text)
    assert(opts.color and opts.sound == defines.print_sound.never)
  end
  C.game({ p })
  game.print = function(text, opts)
    assert(text == "[Claude] Power is fine.", text)
    assert(opts.color)
  end
end
return { ok_broadcast = setup, ok_private = setup, player_not_found = setup, bad_request = setup }
