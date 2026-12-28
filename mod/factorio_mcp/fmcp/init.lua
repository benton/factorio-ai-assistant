-- event_handler library: the same code runs as a mod (control.lua) and as a
-- soft-mod injected into a save next to freeplay (cmd/fmcp-softmod).
local envelope = require("fmcp.envelope")
local api = require("fmcp.api")
local chat = require("fmcp.chat")

local lib = {
  events = { [defines.events.on_console_chat] = chat.on_console_chat },
}

function lib.add_remote_interface()
  local interface = {}
  for name, fn in pairs(api) do interface[name] = envelope.wrap(fn) end
  remote.add_interface("factorio_mcp", interface)
end

return lib
