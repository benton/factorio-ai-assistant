local args = require("fmcp.args")
local players = require("fmcp.players")
local library = require("fmcp.library")
local fail = require("fmcp.envelope").fail

local M = {}

-- MAX_STRING caps an exported string so one reply stays well inside RCON limits.
M.MAX_STRING = 1048576

local function capped(s)
  if #s > M.MAX_STRING then
    fail("too_large", string.format("blueprint string is %d bytes, more than %d", #s, M.MAX_STRING))
  end
  return s
end

local EXPORTABLE = { blueprint = true, ["blueprint-book"] = true }

-- record_string exports a library record: a blueprint or a book.
local function record_string(rec)
  if rec.is_preview then fail("record_preview", "record is a preview and cannot be read") end
  if not EXPORTABLE[rec.type] then
    fail("bad_request", "only blueprints and books can be exported, not " .. tostring(library.WIRE[rec.type] or rec.type))
  end
  return capped(rec.export_record())
end

-- cursor_string exports what the player holds: a library record picked from
-- the library (cursor_record), or a blueprint or book item in cursor_stack.
local function cursor_string(p)
  local rec = p.cursor_record
  if rec ~= nil and rec.valid ~= false then return record_string(rec) end
  local cs = p.cursor_stack
  if not (cs and cs.valid_for_read) then fail("cursor_empty", "cursor is empty") end
  if not (cs.is_blueprint or cs.is_blueprint_book) then
    fail("bad_request", "cursor holds " .. cs.name .. ", not a blueprint or book")
  end
  return capped(cs.export_stack())
end

-- export_blueprint returns the exchange string of a Game library blueprint or
-- book (library_path) or of what the player holds (cursor = true). Only a
-- cursor export needs the player to be connected.
function M.export_blueprint(a)
  if (a.library_path ~= nil) == (a.cursor == true) then
    fail("bad_request", "give exactly one of library_path or cursor")
  end
  if a.cursor then return { blueprint_string = cursor_string(players.get(a)) } end
  local path = args.string(a, "library_path")
  local expected = args.string(a, "expected_checksum", true)
  local rec, names = library.resolve(path)
  if rec == nil then fail("bad_request", "library_path must name a blueprint or book, not the library root") end
  local s = record_string(rec)
  local sum = library.checksum(rec)
  if expected ~= nil and expected ~= sum then
    fail("record_changed", "record at " .. path .. " changed (checksum " .. sum .. ")")
  end
  return { blueprint_string = s, source = { path = path, names = names, checksum = sum } }
end

return M
