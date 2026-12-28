package contract

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// prelude stubs the Factorio globals every test needs. Worlds come from stubs/<function>.lua.
const prelude = `
defines = {
  inventory = { character_main = 1 },
  build_check_type = { script = 0, manual = 1 },
  flow_precision_index = { five_seconds = 0, one_minute = 1 },
  direction = { north = 0, east = 4, south = 8, west = 12 },
  controllers = { character = 1, remote = 7 },
  events = { on_console_chat = 100 },
  build_mode = { normal = 0, forced = 1, superforced = 2 },
  entity_status = { working = 1, no_power = 2, no_ingredients = 3, item_ingredient_shortage = 4,
    full_output = 5, disabled_by_control_behavior = 6, normal = 12 },
  train_state = { on_the_path = 0, path_lost = 1, no_schedule = 2, no_path = 3, arrive_signal = 4,
    wait_signal = 5, arrive_station = 6, wait_station = 7, manual_control_stop = 8, manual_control = 9,
    destination_full = 10 },
  wire_connector_id = { circuit_red = 1, circuit_green = 2, combinator_input_red = 1,
    combinator_input_green = 2, combinator_output_red = 3, combinator_output_green = 4,
    pole_copper = 5, power_switch_left_copper = 5, power_switch_right_copper = 6 },
  wire_type = { red = 1, green = 2, copper = 3 },
  gui_type = { entity = 3 },
  print_sound = { always = 0, never = 1, use_player_settings = 2 },
}
__interfaces = {}
__events = {}
remote = { add_interface = function(name, t) __interfaces[name] = t end }
script = {
  on_event = function(id, fn) __events[id] = fn end,
  on_init = function(fn) __on_init = fn end,
}
storage = {}
-- event_handler stand-in: registers a lib at once (the real one waits for on_init/on_load).
package.preload["event_handler"] = function()
  return { add_lib = function(lib)
    if lib.add_remote_interface then lib.add_remote_interface() end
    for id, fn in pairs(lib.events or {}) do script.on_event(id, fn) end
  end }
end
`

// TestLuaContract runs every fixture against the mod with stubbed game objects.
func TestLuaContract(t *testing.T) {
	fixtures, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		if f.GoOnly {
			continue
		}
		t.Run(f.Function+"/"+f.Case, func(t *testing.T) {
			got, err := RunLua(f.Function, f.Case, string(f.Request))
			if err != nil {
				t.Fatal(err)
			}
			ok, err := EqualJSON(f.Response, []byte(got))
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				t.Errorf("response mismatch\nwant %s\n got %s", f.Response, got)
			}
		})
	}
}

// RunLua loads the mod into a fresh state, applies stubs/<fn>.lua[case], and
// calls the remote function with the request JSON.
func RunLua(fn, cas, request string) (string, error) {
	L := lua.NewState()
	defer L.Close()
	mod := filepath.Join(Dir(), "..", "mod", "factorio_mcp")
	stubs := filepath.Join(Dir(), "stubs")
	installHelpers(L)
	script := fmt.Sprintf("package.path = %q .. ';' .. %q\n%s", mod+"/?.lua", stubs+"/?.lua", prelude)
	if err := L.DoString(script); err != nil {
		return "", err
	}
	// A case is a setup function, or {setup, after} where after runs once
	// control.lua is loaded (to fire events at the mod's handlers).
	if err := L.DoString(fmt.Sprintf(`local cases = dofile(%q); local c = cases[%q]
		if not c then error("no stub for case %s") end
		if type(c) == "function" then c = { setup = c } end
		__after = c.after; c.setup()`, filepath.Join(stubs, fn+".lua"), cas, cas)); err != nil {
		return "", err
	}
	if err := L.DoFile(filepath.Join(mod, "control.lua")); err != nil {
		return "", err
	}
	if err := L.DoString(`if __after then __after() end`); err != nil {
		return "", err
	}
	iface := L.GetField(L.GetGlobal("__interfaces"), "factorio_mcp")
	f := L.GetField(iface, fn)
	if f == lua.LNil {
		return "", fmt.Errorf("remote function %s not registered", fn)
	}
	if err := L.CallByParam(lua.P{Fn: f, NRet: 1, Protect: true}, lua.LString(request)); err != nil {
		return "", err
	}
	return L.Get(-1).String(), nil
}

// installHelpers provides helpers.json_to_table / table_to_json with Factorio's
// behaviour: empty tables serialise as {}, invalid JSON decodes to nil.
func installHelpers(L *lua.LState) {
	h := L.NewTable()
	L.SetField(h, "table_to_json", L.NewFunction(func(L *lua.LState) int {
		b, err := json.Marshal(toGo(L.CheckAny(1)))
		if err != nil {
			L.RaiseError("table_to_json: %v", err)
		}
		L.Push(lua.LString(b))
		return 1
	}))
	L.SetField(h, "json_to_table", L.NewFunction(func(L *lua.LState) int {
		var v any
		if err := json.Unmarshal([]byte(L.CheckString(1)), &v); err != nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(toLua(L, v))
		return 1
	}))
	L.SetGlobal("helpers", h)
}

func toGo(v lua.LValue) any {
	switch x := v.(type) {
	case lua.LBool:
		return bool(x)
	case lua.LNumber:
		return float64(x)
	case lua.LString:
		return string(x)
	case *lua.LTable:
		n, keys := x.MaxN(), 0
		x.ForEach(func(lua.LValue, lua.LValue) { keys++ })
		if n > 0 && n == keys {
			arr := make([]any, n)
			for i := 1; i <= n; i++ {
				arr[i-1] = toGo(x.RawGetInt(i))
			}
			return arr
		}
		m := map[string]any{}
		x.ForEach(func(k, val lua.LValue) { m[k.String()] = toGo(val) })
		return m
	}
	return nil
}

func toLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case bool:
		return lua.LBool(x)
	case float64:
		return lua.LNumber(x)
	case string:
		return lua.LString(x)
	case []any:
		t := L.NewTable()
		for i, e := range x {
			t.RawSetInt(i+1, toLua(L, e))
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, e := range x {
			t.RawSetString(k, toLua(L, e))
		}
		return t
	}
	return lua.LNil
}

// TestLuaUnit runs every unit/*.lua file, a plain script of asserts, against the mod.
func TestLuaUnit(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(Dir(), "unit", "*.lua"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			if err := RunLuaUnit(f); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// RunLuaUnit loads the mod path and prelude into a fresh state and runs file.
func RunLuaUnit(file string) error {
	L := lua.NewState()
	defer L.Close()
	mod := filepath.Join(Dir(), "..", "mod", "factorio_mcp")
	stubs := filepath.Join(Dir(), "stubs")
	installHelpers(L)
	script := fmt.Sprintf("package.path = %q .. ';' .. %q\n%s", mod+"/?.lua", stubs+"/?.lua", prelude)
	if err := L.DoString(script); err != nil {
		return err
	}
	return L.DoFile(file)
}
