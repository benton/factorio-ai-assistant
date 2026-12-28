-- Response envelope shared by every remote function: {v, ok, data|error}.
local M = {}

M.VERSION = 2

local Failure = {}

-- fail raises a contract error; wrap turns it into an error envelope.
function M.fail(code, message)
  error(setmetatable({ code = code, message = message }, Failure), 0)
end

-- wrap adapts fn(args) -> data into a remote function taking and returning JSON.
function M.wrap(fn)
  return function(json)
    local ok, result = xpcall(function()
      if type(json) ~= "string" then
        M.fail("bad_request", "argument must be a JSON string")
      end
      local args = helpers.json_to_table(json)
      if type(args) ~= "table" then
        M.fail("bad_request", "argument is not a JSON object")
      end
      return fn(args)
    end, function(e)
      if getmetatable(e) == Failure then return e end
      return { code = "internal", message = debug.traceback(tostring(e), 2) }
    end)
    local out
    if ok then
      out = { v = M.VERSION, ok = true, data = result or {} }
    else
      out = { v = M.VERSION, ok = false, error = { code = result.code, message = result.message } }
    end
    return helpers.table_to_json(out)
  end
end

return M
