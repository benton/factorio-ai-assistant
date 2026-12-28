//go:build integration

package integration

// Probes for the read-only game-state functions (machine_status, inspect_entities,
// get_selected, list_trains, list_train_stops, list_map_tags, trace_circuit_network,
// list_electric_networks). The headless server has no player, so the functions
// themselves can only answer player_not_found here; each probe replays in raw /sc
// the exact API reads its module makes, on seeded entities. Findings: docs/notes.md,
// "Game state reads: live check". get_selected's LuaPlayer.selected/opened reads
// need a connected player and are not probed.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"bentonroberts.com/factorio/mcp/internal/adapter/rcon"
	"bentonroberts.com/factorio/mcp/internal/domain"
)

func TestStateReadsNeedPlayer(t *testing.T) {
	freshMapOnly(t)
	ctx := context.Background()
	g := rcon.NewGame(conn)
	area := domain.Area{LeftTop: domain.Position{X: -8, Y: -8}, RightBottom: domain.Position{X: 8, Y: 8}}
	target := domain.Target{Name: "iron-chest", Position: domain.Position{X: 0.5, Y: 0.5}}
	calls := map[string]func() error{
		"machine_status": func() error { _, err := g.MachineStatus(ctx, 1, domain.MachineQuery{Area: area}); return err },
		"inspect_entities": func() error {
			_, err := g.InspectEntities(ctx, 1, domain.InspectEntitiesQuery{Targets: []domain.Target{target}})
			return err
		},
		"get_selected":     func() error { _, err := g.Selected(ctx, 1); return err },
		"list_trains":      func() error { _, err := g.ListTrains(ctx, 1, domain.TrainQuery{}); return err },
		"list_train_stops": func() error { _, err := g.ListTrainStops(ctx, 1, domain.StopQuery{}); return err },
		"list_map_tags":    func() error { _, err := g.ListMapTags(ctx, 1, domain.TagQuery{}); return err },
		"trace_circuit_network": func() error {
			_, err := g.TraceCircuit(ctx, 1, domain.CircuitQuery{Entity: target, Wire: "red"})
			return err
		},
		"list_electric_networks": func() error { _, err := g.ElectricNetworks(ctx, 1, area); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, domain.ErrPlayerNotFound) {
			t.Errorf("%s without a player: %v, want player_not_found", name, err)
		}
	}
}

// TestMachineReadAPIs replays machines.lua and inspect.lua's status, recipe and inventory reads.
func TestMachineReadAPIs(t *testing.T) {
	freshMapOnly(t)
	prepare(t)
	var r struct {
		Status, Recipe, Quality, RecipeObj string
		InvNames                           map[string]string
		Input                              []struct {
			Name, Quality string
			Count         int
		}
		Bar, Empty, Slots              int
		SupportsBar                    bool
		ChestInv, ChestStatus, Furnace string
		FurnaceInvs                    map[string]string
		ChestNetNil, ChestBufNil       bool
		ProgressTypes                  string
		PrevRecipe, PrevQuality        string
		FurnaceRecipe                  string
	}
	lua(t, `
local s, f = game.surfaces.nauvis, game.forces.player
local function sn(v) for k, x in pairs(defines.entity_status) do if x == v then return k end end end
local a = s.create_entity{name = "assembling-machine-2", position = {0.5, 0.5}, force = f}
a.set_recipe("iron-gear-wheel")
a.get_inventory(defines.inventory.crafter_input).insert{name = "iron-plate", count = 4}
local rec, q = a.get_recipe()
local r = {status = sn(a.status), recipe = rec.name, quality = q.name, recipeObj = rec.object_name, invNames = {}}
for i = 1, a.get_max_inventory_index() do r.invNames[tostring(i)] = a.get_inventory_name(i) or "nil" end
r.input = a.get_inventory(defines.inventory.crafter_input).get_contents()
local c = s.create_entity{name = "iron-chest", position = {5.5, 0.5}, force = f}
c.insert{name = "iron-plate", count = 5}
local ci = c.get_inventory(defines.inventory.chest)
r.supportsBar, r.bar, r.empty, r.slots = ci.supports_bar(), ci.get_bar(), ci.count_empty_stacks(false, false), #ci
r.chestInv, r.chestStatus = c.get_inventory_name(1), sn(c.status)
local fu = s.create_entity{name = "stone-furnace", position = {10, 0}, force = f}
r.furnace = type(fu.previous_recipe)
r.furnaceInvs = {}
for i = 1, fu.get_max_inventory_index() do r.furnaceInvs[tostring(i)] = fu.get_inventory_name(i) or "nil" end
r.chestNetNil, r.chestBufNil = c.electric_network_id == nil, c.electric_buffer_size == nil
r.progressTypes = type(a.crafting_progress) .. " " .. type(a.products_finished) .. " " .. type(fu.crafting_progress) .. " " .. type(fu.products_finished)
rcon.print(helpers.table_to_json(r))`, &r)
	if r.Status != "no_power" {
		t.Errorf("unpowered assembler status %q, want no_power", r.Status)
	}
	if r.Recipe != "iron-gear-wheel" || r.Quality != "normal" || r.RecipeObj != "LuaRecipe" {
		t.Errorf("get_recipe: %q %q %q", r.Recipe, r.Quality, r.RecipeObj)
	}
	wantInv := map[string]string{"1": "nil", "2": "crafter_input", "3": "crafter_output", "4": "crafter_modules",
		"5": "nil", "6": "nil", "7": "assembling_machine_dump", "8": "crafter_trash"}
	for i, n := range wantInv {
		if r.InvNames[i] != n {
			t.Errorf("assembler inventory %s is %q, want %q (all: %v)", i, r.InvNames[i], n, r.InvNames)
		}
	}
	if r.FurnaceInvs["1"] != "fuel" || r.FurnaceInvs["6"] != "burnt_result" {
		t.Errorf("stone furnace inventory names: %v, want 1 fuel, 6 burnt_result", r.FurnaceInvs)
	}
	if r.ProgressTypes != "number number number number" {
		t.Errorf("crafting_progress/products_finished types (assembler, furnace): %s", r.ProgressTypes)
	}
	if !r.ChestNetNil || !r.ChestBufNil {
		t.Errorf("chest electric_network_id nil=%v electric_buffer_size nil=%v, want both nil", r.ChestNetNil, r.ChestBufNil)
	}
	if len(r.Input) != 1 || r.Input[0].Name != "iron-plate" || r.Input[0].Quality != "normal" || r.Input[0].Count != 4 {
		t.Errorf("crafter_input get_contents: %+v", r.Input)
	}
	if !r.SupportsBar || r.Slots != 32 || r.Bar != 33 || r.Empty != 31 {
		t.Errorf("chest bar: supports=%v slots=%d bar=%d empty=%d, want true 32 33 31", r.SupportsBar, r.Slots, r.Bar, r.Empty)
	}
	if r.ChestInv != "chest" || r.ChestStatus != "normal" {
		t.Errorf("chest inventory name %q status %q", r.ChestInv, r.ChestStatus)
	}
	if r.Furnace != "nil" {
		t.Errorf("fresh furnace previous_recipe is %s, want nil", r.Furnace)
	}

	// A furnace that has smelted its one ore keeps previous_recipe = {name = LuaRecipePrototype, quality = LuaQualityPrototype}.
	lua(t, `
local fu = game.surfaces.nauvis.find_entity("stone-furnace", {10, 0})
fu.insert{name = "coal", count = 5}
fu.insert{name = "iron-ore", count = 2}
rcon.print("{}")`, &struct{}{})
	// The furnace picks its recipe on a later tick and drops it once the ore is gone.
	deadline := time.Now().Add(20 * time.Second)
	for r.PrevRecipe == "" && time.Now().Before(deadline) {
		time.Sleep(time.Second)
		lua(t, `
local fu = game.surfaces.nauvis.find_entity("stone-furnace", {10, 0})
local pr, rec = fu.previous_recipe, fu.get_recipe()
local out = {}
if rec then out.furnaceRecipe = rec.name end
if pr then out.prevRecipe, out.prevQuality = pr.name.name, pr.quality.name end
rcon.print(helpers.table_to_json(out))`, &r)
	}
	if r.FurnaceRecipe != "iron-plate" {
		t.Errorf("smelting furnace get_recipe %q, want iron-plate", r.FurnaceRecipe)
	}
	if r.PrevRecipe != "iron-plate" || r.PrevQuality != "normal" {
		t.Errorf("furnace previous_recipe: %q %q, want iron-plate normal", r.PrevRecipe, r.PrevQuality)
	}
}

func TestFluidReadAPIs(t *testing.T) {
	freshMapOnly(t)
	prepare(t)
	var r struct {
		Water      float64
		FluidboxOK bool
	}
	lua(t, `
local st = game.surfaces.nauvis.create_entity{name = "storage-tank", position = {20, 0}, force = game.forces.player}
st.insert_fluid{name = "water", amount = 100}
rcon.print(helpers.table_to_json{water = st.get_fluid_contents().water, fluidboxOK = pcall(function() return st.fluidbox end)})`, &r)
	if r.Water != 100 {
		t.Errorf("get_fluid_contents().water = %v, want 100", r.Water)
	}
	if r.FluidboxOK {
		t.Log("LuaEntity.fluidbox is readable now; fluid temperature could be reported")
	}
}

// TestCircuitReadAPIs replays view.circuit_connectors, inspect's circuit facet and the trace walk.
func TestCircuitReadAPIs(t *testing.T) {
	freshMapOnly(t)
	prepare(t)
	type net struct {
		ID      int `json:"id"`
		Signals []struct {
			Name, Type string
			Quality    *string
			Count      int
		} `json:"signals"`
	}
	type conn struct {
		Owner         string `json:"owner"`
		ID, WireType  int
		Origin        int
		TargetObjName string
	}
	var r struct {
		IDs                       map[string]int
		WireType                  map[string]int
		Const, Pole, AcIn, AcOut  net
		Chest                     net
		AcKeys                    []int
		PoleConns, PoleCopper     []conn
		UnwiredChest, UnwiredKeys int
		PoleGreen                 bool
	}
	lua(t, `
local s, f = game.surfaces.nauvis, game.forces.player
local W = defines.wire_connector_id
local cc = s.create_entity{name = "constant-combinator", position = {0.5, 10.5}, force = f}
cc.get_or_create_control_behavior().add_section().set_slot(1, {value = {type = "virtual", name = "signal-A", quality = "normal"}, min = 3})
local p1 = s.create_entity{name = "small-electric-pole", position = {2.5, 10.5}, force = f}
local p2 = s.create_entity{name = "small-electric-pole", position = {6.5, 10.5}, force = f}
local ac = s.create_entity{name = "arithmetic-combinator", position = {8.5, 10}, force = f}
local ch = s.create_entity{name = "iron-chest", position = {11.5, 10.5}, force = f}
s.create_entity{name = "iron-chest", position = {13.5, 10.5}, force = f}
cc.get_wire_connector(W.circuit_red, true).connect_to(p1.get_wire_connector(W.circuit_red, true), false)
p1.get_wire_connector(W.circuit_red, true).connect_to(p2.get_wire_connector(W.circuit_red, true), false)
p2.get_wire_connector(W.circuit_red, true).connect_to(ac.get_wire_connector(W.combinator_input_red, true), false)
ac.get_wire_connector(W.combinator_output_red, true).connect_to(ch.get_wire_connector(W.circuit_red, true), false)
rcon.print("{}")`, &struct{}{})

	deadline := time.Now().Add(15 * time.Second)
	for {
		time.Sleep(time.Second)
		lua(t, `
local s = game.surfaces.nauvis
local W = defines.wire_connector_id
local function at(n, x, y) return s.find_entity(n, {x, y}) end
local cc, p1, ac = at("constant-combinator", 0.5, 10.5), at("small-electric-pole", 2.5, 10.5), at("arithmetic-combinator", 8.5, 10)
local ch, lone = at("iron-chest", 11.5, 10.5), at("iron-chest", 13.5, 10.5)
local function net(e, id)
  local n = e.get_circuit_network(id)
  if not n then return {id = 0, signals = {}} end
  local sig = {}
  for i, x in ipairs(n.signals or {}) do sig[i] = {name = x.signal.name, type = x.signal.type, quality = x.signal.quality, count = x.count} end
  return {id = n.network_id, signals = #sig > 0 and sig or nil}
end
local function conns(c)
  local out = {}
  for i, x in ipairs(c and c.connections or {}) do
    out[i] = {owner = x.target.owner.name, id = x.target.wire_connector_id, wireType = x.target.wire_type, origin = x.origin, targetObjName = x.target.object_name}
  end
  return out
end
local r = {ids = {}, wireType = {}, acKeys = {}}
for k, v in pairs(W) do r.ids[k] = v end
for k, v in pairs(defines.wire_type) do r.wireType[k] = v end
r.const, r.pole = net(cc, W.circuit_red), net(p1, W.circuit_red)
r.acIn, r.acOut, r.chest = net(ac, W.combinator_input_red), net(ac, W.combinator_output_red), net(ch, W.circuit_red)
for k in pairs(ac.get_wire_connectors(false)) do r.acKeys[#r.acKeys + 1] = k end
table.sort(r.acKeys)
r.poleConns = conns(p1.get_wire_connector(W.circuit_red, false))
r.poleCopper = conns(p1.get_wire_connector(W.pole_copper, false))
r.poleGreen = p1.get_wire_connector(W.circuit_green, false) ~= nil
r.unwiredChest = lone.get_wire_connector(W.circuit_red, false) == nil and 1 or 0
r.unwiredKeys = 0
for _ in pairs(lone.get_wire_connectors(false) or {}) do r.unwiredKeys = r.unwiredKeys + 1 end
rcon.print(helpers.table_to_json(r))`, &r)
		if len(r.Const.Signals) > 0 || time.Now().After(deadline) {
			break
		}
	}

	want := map[string]int{"circuit_red": 1, "circuit_green": 2, "combinator_input_red": 1, "combinator_input_green": 2,
		"combinator_output_red": 3, "combinator_output_green": 4, "pole_copper": 5}
	for k, v := range want {
		if r.IDs[k] != v {
			t.Errorf("defines.wire_connector_id.%s = %d, want %d (all: %v)", k, r.IDs[k], v, r.IDs)
		}
	}
	for name, n := range map[string]net{"constant combinator": r.Const, "pole": r.Pole, "combinator input": r.AcIn} {
		if n.ID == 0 || len(n.Signals) != 1 || n.Signals[0].Name != "signal-A" || n.Signals[0].Type != "virtual" || n.Signals[0].Count != 3 {
			t.Errorf("%s red network: %+v", name, n)
		} else if n.Signals[0].Quality != nil {
			t.Logf("%s: SignalID.quality is now %q (was nil)", name, *n.Signals[0].Quality)
		}
	}
	if r.Const.ID != r.Pole.ID || r.Pole.ID != r.AcIn.ID {
		t.Errorf("one red wire should be one network: %d %d %d", r.Const.ID, r.Pole.ID, r.AcIn.ID)
	}
	// The (unpowered) combinator's output is a separate network shared with the chest; signals nil there.
	if r.AcOut.ID == 0 || r.AcOut.ID == r.AcIn.ID || r.Chest.ID != r.AcOut.ID || len(r.Chest.Signals) != 0 {
		t.Errorf("combinator output / chest network: out=%+v in=%d chest=%+v", r.AcOut, r.AcIn.ID, r.Chest)
	}
	if !slices.Equal(r.AcKeys, []int{1, 2, 3, 4}) {
		t.Errorf("arithmetic combinator get_wire_connectors(false) keys %v, want the four combinator ids 1..4", r.AcKeys)
	}
	if len(r.PoleConns) != 2 || r.PoleConns[0].TargetObjName != "LuaWireConnector" {
		t.Fatalf("pole red connections: %+v", r.PoleConns)
	}
	owners := []string{r.PoleConns[0].Owner, r.PoleConns[1].Owner}
	slices.Sort(owners)
	if !slices.Equal(owners, []string{"constant-combinator", "small-electric-pole"}) {
		t.Errorf("pole red connection target owners %v", owners)
	}
	for _, c := range r.PoleConns {
		if c.WireType != r.WireType["red"] || c.ID != 1 {
			t.Errorf("red connection target: %+v (wire_type red=%d)", c, r.WireType["red"])
		}
	}
	if len(r.PoleCopper) == 0 || r.PoleCopper[0].WireType != r.WireType["copper"] {
		t.Errorf("copper connections live on pole_copper only: %+v", r.PoleCopper)
	}
	if !r.PoleGreen {
		t.Errorf("a pole should expose its unwired circuit_green connector")
	}
	if r.UnwiredChest != 1 || r.UnwiredKeys != 0 {
		t.Errorf("unwired chest: connector nil=%d, get_wire_connectors(false) has %d keys; trace relies on nil", r.UnwiredChest, r.UnwiredKeys)
	}
}

// TestTrainReadAPIs replays trains.lua's train and stop reads.
func TestTrainReadAPIs(t *testing.T) {
	freshMapOnly(t)
	prepare(t)
	var r struct {
		Trains, FrontMovers, BackMovers, CargoWagons int
		State, Group                                 string
		Manual                                       bool
		FrontX                                       float64
		Records0, Current0, Records, Current         int
		Stations                                     []string
		Contents                                     []struct {
			Name, Quality string
			Count         int
		}
		Fluids                   map[string]float64
		Stops, AllStops, NoStops int
		Limit                    float64
		Count, Incoming          int
		StopName, StopStatus     string
	}
	lua(t, `
local s, f = game.surfaces.nauvis, game.forces.player
local function sn(v) for k, x in pairs(defines.entity_status) do if x == v then return k end end end
for i = 0, 19 do s.create_entity{name = "straight-rail", position = {-19 + 2 * i, 31}, direction = defines.direction.east, force = f} end
local stop = s.create_entity{name = "train-stop", position = {15, 29}, direction = defines.direction.east, force = f}
stop.backer_name = "Probe"
local loco = s.create_entity{name = "locomotive", position = {-6, 31}, direction = defines.direction.east, force = f}
local wag = s.create_entity{name = "cargo-wagon", position = {-13, 31}, direction = defines.direction.east, force = f}
wag.insert{name = "iron-plate", count = 50}
local trains = game.train_manager.get_trains{surface = s, force = f}
local tr = trains[1]
local r = {trains = #trains, manual = tr.manual_mode, group = tr.group, fluids = tr.get_fluid_contents(), contents = tr.get_contents()}
for k, v in pairs(defines.train_state) do if v == tr.state then r.state = k end end
r.frontMovers, r.backMovers, r.cargoWagons = #tr.locomotives.front_movers, #tr.locomotives.back_movers, #tr.cargo_wagons
r.frontX = tr.front_stock.position.x
local sch = tr.get_schedule()
r.records0, r.current0 = #sch.get_records(), sch.current
sch.add_record{station = "Probe"}
sch.add_record{station = "Nowhere"}
sch.go_to_station(2)
local recs = sch.get_records()
r.records, r.current, r.stations = #recs, sch.current, {recs[1].station, recs[2].station}
local stops = game.train_manager.get_train_stops{surface = s, force = f, station_name = "Probe"}
r.stops = #stops
r.allStops = #game.train_manager.get_train_stops{surface = s, force = f}
r.noStops = #game.train_manager.get_train_stops{surface = s, force = f, station_name = "Nope"}
local st = stops[1]
r.stopName, r.limit, r.count, r.incoming, r.stopStatus = st.backer_name, st.trains_limit, st.trains_count, #st.get_train_stop_trains(), sn(st.status)
rcon.print(helpers.table_to_json(r))`, &r)
	if r.Trains != 1 || r.FrontMovers != 1 || r.BackMovers != 0 || r.CargoWagons != 1 || r.FrontX != -6 {
		t.Errorf("train shape: %+v", r)
	}
	if r.State != "manual_control" || !r.Manual {
		t.Errorf("new train state %q manual=%v, want manual_control true", r.State, r.Manual)
	}
	if r.Group != "" {
		t.Errorf("ungrouped train group %q, want empty string", r.Group)
	}
	if r.Records0 != 0 || r.Current0 != 1 {
		t.Errorf("no schedule: %d records (get_records() is {} not nil) current %d", r.Records0, r.Current0)
	}
	if r.Records != 2 || r.Current != 2 || !slices.Equal(r.Stations, []string{"Probe", "Nowhere"}) {
		t.Errorf("schedule: %d records current %d stations %v, want 2, 2 (1-based), [Probe Nowhere]", r.Records, r.Current, r.Stations)
	}
	if len(r.Contents) != 1 || r.Contents[0].Name != "iron-plate" || r.Contents[0].Quality != "normal" || r.Contents[0].Count != 50 {
		t.Errorf("train get_contents: %+v", r.Contents)
	}
	if len(r.Fluids) != 0 {
		t.Errorf("train fluids: %v", r.Fluids)
	}
	if r.Stops != 1 || r.AllStops != 1 || r.NoStops != 0 || r.StopName != "Probe" {
		t.Errorf("get_train_stops: by name %d, all %d, unknown name %d, %q", r.Stops, r.AllStops, r.NoStops, r.StopName)
	}
	if r.Limit != 4294967295 {
		t.Errorf("unset trains_limit = %v, want 2^32-1 (trains.NO_LIMIT)", r.Limit)
	}
	if r.Count != 0 || r.Incoming != 1 {
		t.Errorf("stop trains_count %d, get_train_stop_trains %d, want 0, 1 (the scheduled train)", r.Count, r.Incoming)
	}
	if r.StopStatus != "not_connected_to_rail" {
		t.Errorf("stop off the rail: status %q, want not_connected_to_rail", r.StopStatus)
	}
}

func TestChartTagReadAPIs(t *testing.T) {
	freshMapOnly(t)
	var r struct {
		Added                bool
		N, AreaN, Far        int
		Number               int
		Text, Type, IconName string
		NoUser               bool
	}
	lua(t, `
local s, f = game.surfaces.nauvis, game.forces.player
for _, t in pairs(f.find_chart_tags(s)) do t.destroy() end
local tag = f.add_chart_tag(s, {position = {0, 0}, text = "probe", icon = {type = "virtual", name = "signal-A"}})
local all = f.find_chart_tags(s)
local r = {added = tag ~= nil, n = #all, areaN = #f.find_chart_tags(s, {{-10, -10}, {10, 10}}), far = #f.find_chart_tags(s, {{100, 100}, {110, 110}})}
local x = all[1]
if x then r.number, r.text, r.type, r.iconName, r.noUser = x.tag_number, x.text, x.icon.type, x.icon.name, x.last_user == nil end
rcon.print(helpers.table_to_json(r))`, &r)
	if !r.Added {
		t.Fatal("add_chart_tag returned nil; it worked headless on an uncharted chunk before")
	}
	if r.N != 1 || r.AreaN != 1 || r.Far != 0 {
		t.Errorf("find_chart_tags: all %d, area %d, far area %d", r.N, r.AreaN, r.Far)
	}
	if r.Text != "probe" || r.Type != "virtual" || r.IconName != "signal-A" || !r.NoUser {
		t.Errorf("tag fields: %+v", r)
	}
	if r.Number != 0 {
		t.Errorf("first tag's tag_number %d, want 0", r.Number)
	}
}

func TestElectricReadAPIs(t *testing.T) {
	freshMapOnly(t)
	prepare(t)
	var r struct {
		A, B, Far        int
		Output, Input    string
		Flow             float64
		StatsObj         string
		InNet, Connected bool
	}
	lua(t, `
local s, f = game.surfaces.nauvis, game.forces.player
local a = s.create_entity{name = "small-electric-pole", position = {2.5, 50.5}, force = f}
local b = s.create_entity{name = "small-electric-pole", position = {6.5, 50.5}, force = f}
local far = s.create_entity{name = "small-electric-pole", position = {40.5, 50.5}, force = f}
local m = s.create_entity{name = "assembling-machine-2", position = {5.5, 52.5}, force = f}
local st = a.electric_network_statistics
rcon.print(helpers.table_to_json{a = a.electric_network_id, b = b.electric_network_id, far = far.electric_network_id,
  output = type(st.output_counts), input = type(st.input_counts), statsObj = st.object_name,
  flow = st.get_flow_count{name = "assembling-machine-2", category = "input", precision_index = defines.flow_precision_index.one_minute, count = false},
  inNet = m.electric_network_id == a.electric_network_id, connected = m.is_connected_to_electric_network()})`, &r)
	if r.A == 0 || r.A != r.B || r.Far == r.A {
		t.Errorf("electric_network_id: pair %d %d, far %d", r.A, r.B, r.Far)
	}
	if r.Output != "table" || r.Input != "table" {
		t.Errorf("electric_network_statistics counts: %s %s (%s)", r.Output, r.Input, r.StatsObj)
	}
	if !r.InNet {
		t.Errorf("assembler in pole reach should share the pole's electric_network_id")
	}
	if r.Connected {
		t.Errorf("assembler on a network with no source: is_connected_to_electric_network true, want false")
	}
	t.Logf("stats %s, flow %v", r.StatsObj, r.Flow)
}
