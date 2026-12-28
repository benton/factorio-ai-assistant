package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

type fakeGame struct {
	domain.GamePort
	gotBP domain.Blueprint
	err   error

	gotMachine    domain.MachineQuery
	gotInspectEnt domain.InspectEntitiesQuery
	gotTrains     domain.TrainQuery
	gotStops      domain.StopQuery
	gotTags       domain.TagQuery
	gotCircuit    domain.CircuitQuery
	gotElectric   domain.Area
	gotInspect    domain.InspectQuery
	gotList       domain.LibraryQuery
	gotRef        domain.LibraryRef
	calls         int
}

func (f *fakeGame) InspectBlueprints(_ context.Context, q domain.InspectQuery) (domain.InspectResult, error) {
	f.gotInspect = q
	r := domain.BlueprintInspection{Path: "1", Names: []string{"Smelter"}, Checksum: "abc"}
	if q.Detail == "full" {
		// Real entities, as get_blueprint_entities() returns them (live bug: the output schema typed them as integers).
		r.Entities = json.RawMessage(`[{"entity_number":1,"name":"curved-rail-a","position":{"x":4933,"y":1104},"direction":2},` +
			`{"entity_number":2,"name":"decider-combinator","position":{"x":1.5,"y":2},"control_behavior":{"decider_conditions":{"conditions":[{"first_signal":{"name":"signal-W","type":"virtual"},"constant":1,"comparator":"<"}]}}}]`)
		r.Total = 2
	}
	return domain.InspectResult{Results: []domain.BlueprintInspection{r}, Truncated: true}, f.err
}

func (f *fakeGame) ListLibrary(_ context.Context, q domain.LibraryQuery) (domain.LibraryListing, error) {
	f.gotList = q
	return domain.LibraryListing{Root: domain.LibraryNode{Path: q.Path, Type: "book"}}, f.err
}

func (f *fakeGame) PlaceLibraryBlueprint(_ context.Context, _ domain.PlayerIndex, ref domain.LibraryRef, _ domain.Position, _ domain.Direction) (domain.Placement, error) {
	f.calls++
	f.gotRef = ref
	return domain.Placement{GhostCount: 2}, f.err
}

func (f *fakeGame) MachineStatus(_ context.Context, _ domain.PlayerIndex, q domain.MachineQuery) (domain.MachineStatus, error) {
	f.gotMachine = q
	return domain.MachineStatus{Counts: map[string]map[string]int{"furnace": {"working": 2}}, Scanned: 2}, f.err
}

func (f *fakeGame) InspectEntities(_ context.Context, _ domain.PlayerIndex, q domain.InspectEntitiesQuery) (domain.EntityDetails, error) {
	f.gotInspectEnt = q
	return domain.EntityDetails{Entities: []domain.EntityDetail{}, Networks: map[string]domain.CircuitNetwork{}}, f.err
}

func (f *fakeGame) Selected(context.Context, domain.PlayerIndex) (domain.Selection, error) {
	return domain.Selection{Surface: "nauvis", Networks: map[string]domain.CircuitNetwork{}, Selected: &domain.EntityDetail{EntityRef: domain.EntityRef{Name: "inserter"}}}, f.err
}

func (f *fakeGame) ListTrains(_ context.Context, _ domain.PlayerIndex, q domain.TrainQuery) (domain.TrainPage, error) {
	f.gotTrains = q
	return domain.TrainPage{Trains: []domain.Train{{ID: 1, State: "wait_station"}}}, f.err
}

func (f *fakeGame) ListTrainStops(_ context.Context, _ domain.PlayerIndex, q domain.StopQuery) (domain.StopPage, error) {
	f.gotStops = q
	return domain.StopPage{Stops: []domain.TrainStop{{BackerName: "Iron Drop", Incoming: []int{}}}}, f.err
}

func (f *fakeGame) ListMapTags(_ context.Context, _ domain.PlayerIndex, q domain.TagQuery) (domain.TagPage, error) {
	f.gotTags = q
	return domain.TagPage{Tags: []domain.MapTag{}}, f.err
}

func (f *fakeGame) TraceCircuit(_ context.Context, _ domain.PlayerIndex, q domain.CircuitQuery) (domain.CircuitTrace, error) {
	f.gotCircuit = q
	return domain.CircuitTrace{Signals: map[string]int{}, Members: []domain.CircuitMember{}}, f.err
}

func (f *fakeGame) ElectricNetworks(_ context.Context, _ domain.PlayerIndex, a domain.Area) (domain.ElectricPage, error) {
	f.gotElectric = a
	return domain.ElectricPage{Networks: []domain.ElectricNetwork{{NetworkID: 3, Examples: []domain.EntityRef{}}}}, f.err
}

func (f *fakeGame) Version(context.Context) (domain.Version, error) {
	t := true
	return domain.Version{Game: "2.0.55", Mod: "0.1.0", SpaceAge: &t}, f.err
}

func (f *fakeGame) Inventory(context.Context, domain.PlayerIndex) (domain.Inventory, error) {
	return domain.Inventory{Items: map[string]int{"iron-plate": 7}}, f.err
}

func (f *fakeGame) PutInCursor(_ context.Context, _ domain.PlayerIndex, bp domain.Blueprint) (int, error) {
	f.gotBP = bp
	return len(bp.Entities), f.err
}

func (f *fakeGame) Say(context.Context, string, *domain.PlayerIndex) error { return f.err }

type fakeConvs struct {
	replied []domain.PlayerIndex
	ended   []domain.PlayerIndex
}

func (c *fakeConvs) Replied(p domain.PlayerIndex) { c.replied = append(c.replied, p) }
func (c *fakeConvs) End(p domain.PlayerIndex) bool {
	c.ended = append(c.ended, p)
	return true
}

func connect(t *testing.T, g domain.GamePort) *mcp.ClientSession {
	return connectOpts(t, g, Options{})
}

func connectOpts(t *testing.T, g domain.GamePort, opts Options) *mcp.ClientSession {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := New(g, opts).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestListTools(t *testing.T) {
	res, err := connect(t, &fakeGame{}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); got != "cancel_deconstruction,clear_placement,dry_run,edit_blueprint,export_blueprint,find_entities,get_inventory,get_selected,get_summary,get_version,inspect_entities,inspect_game_blueprint,list_electric_networks,list_game_blueprints,list_map_tags,list_train_stops,list_trains,machine_status,mark_for_deconstruction,new_blueprint,open_blueprint,place_blueprint,put_in_cursor,query_blueprint,say,trace_circuit_network,use_blueprint" {
		t.Fatalf("tools: %s", got)
	}
}

func TestInventoryTool(t *testing.T) {
	res, err := connect(t, &fakeGame{}).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_inventory", Arguments: map[string]any{"player_index": 1}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"iron-plate":7`) {
		t.Fatalf("structured: %s", b)
	}
}

func TestMachineStatusToolPassesQuery(t *testing.T) {
	g := &fakeGame{}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "machine_status", Arguments: map[string]any{"player_index": 1, "type": "furnace",
			"area": map[string]any{"left_top": map[string]any{"x": 0, "y": 0}, "right_bottom": map[string]any{"x": 32, "y": 16}}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	want := domain.Area{RightBottom: domain.Position{X: 32, Y: 16}}
	if g.gotMachine.Area != want || g.gotMachine.Type != "furnace" || g.gotMachine.Name != "" {
		t.Fatalf("query: %+v", g.gotMachine)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"working":2`) {
		t.Fatalf("structured: %s", b)
	}
}

func TestPutInCursorBusyIsToolError(t *testing.T) {
	g := &fakeGame{err: &domain.GameError{Code: domain.CodeCursorBusy, Message: "cursor holds iron-plate"}}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "put_in_cursor", Arguments: map[string]any{"player_index": 1,
			"entities": []any{map[string]any{"name": "transport-belt", "position": map[string]any{"x": 0.5, "y": 0.5}, "direction": 4}}}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !res.IsError || !strings.Contains(text, "cursor_busy") || !strings.Contains(text, "clear their cursor") {
		t.Fatalf("res=%+v text=%s", res, text)
	}
	if len(g.gotBP.Entities) != 1 || g.gotBP.Entities[0].Direction != domain.East {
		t.Fatalf("bp=%+v", g.gotBP)
	}
}

func TestConversationTools(t *testing.T) {
	convs := &fakeConvs{}
	cs := connectOpts(t, &fakeGame{}, Options{Channel: true, Conversations: convs})
	ctx := context.Background()
	res, err := cs.ListTools(ctx, nil)
	if err != nil || !strings.Contains(toolNames(res), "end_conversation") {
		t.Fatalf("tools: %v %v", toolNames(res), err)
	}
	call := func(name string, args map[string]any) {
		t.Helper()
		if r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args}); err != nil || r.IsError {
			t.Fatalf("%s: %v %+v", name, err, r)
		}
	}
	call("say", map[string]any{"text": "to everyone"})
	call("say", map[string]any{"text": "hi jolly", "player_index": 3})
	call("end_conversation", map[string]any{"player_index": 3})
	if len(convs.replied) != 1 || convs.replied[0] != 3 || len(convs.ended) != 1 || convs.ended[0] != 3 {
		t.Fatalf("replied %v ended %v", convs.replied, convs.ended)
	}
	if !strings.Contains(Instructions(Options{Channel: true, Conversations: convs}), "end_conversation") {
		t.Fatal("instructions must explain conversations")
	}
}

func toolNames(res *mcp.ListToolsResult) string {
	if res == nil {
		return ""
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return strings.Join(names, ",")
}

func TestPlaceLibraryRequiresExactlyOne(t *testing.T) {
	entity := map[string]any{"name": "transport-belt", "position": map[string]any{"x": 0.5, "y": 0.5}}
	for name, args := range map[string]map[string]any{
		"both":    {"library_path": "3/2", "entities": []any{entity}},
		"neither": {},
	} {
		g := &fakeGame{}
		args["player_index"] = 1
		args["origin"] = map[string]any{"x": 0, "y": 0}
		res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "place_blueprint", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		if !res.IsError || !strings.Contains(text, "exactly one") || !strings.Contains(text, "bad_request") || g.calls != 0 {
			t.Fatalf("%s: res=%+v text=%s calls=%d", name, res, text, g.calls)
		}
	}
}

func TestPlaceLibraryByReference(t *testing.T) {
	g := &fakeGame{}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "place_blueprint",
		Arguments: map[string]any{"player_index": 1, "origin": map[string]any{"x": 1, "y": 2}, "library_path": "3/2", "expected_checksum": "abc"}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotRef.Path != "3/2" || g.gotRef.ExpectedChecksum != "abc" || g.calls != 1 {
		t.Fatalf("ref=%+v calls=%d", g.gotRef, g.calls)
	}
}

func TestPlaceLibraryChecksMayAct(t *testing.T) {
	g := &fakeGame{}
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := New(g, Options{MayAct: func(domain.PlayerIndex) bool { return false }}).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "place_blueprint",
		Arguments: map[string]any{"player_index": 1, "origin": map[string]any{"x": 1, "y": 2}, "library_path": "3/2"}})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !res.IsError || !strings.Contains(text, "not_allowed") || g.calls != 0 {
		t.Fatalf("res=%+v text=%s calls=%d", res, text, g.calls)
	}
}

func TestInspectToolPassesQuery(t *testing.T) {
	g := &fakeGame{}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "inspect_game_blueprint",
		Arguments: map[string]any{"paths": []any{"1", "2/3"}, "detail": "full", "limit": 50, "offset": 10,
			"known": map[string]any{"1": "abc"}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	q := g.gotInspect
	if len(q.Paths) != 2 || q.Paths[1] != "2/3" || q.Detail != "full" || q.Limit != 50 || q.Offset != 10 || q.Known["1"] != "abc" {
		t.Fatalf("query=%+v", q)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"results"`) || !strings.Contains(string(b), "Smelter") || !strings.Contains(string(b), `"truncated":true`) ||
		!strings.Contains(string(b), `"curved-rail-a"`) || !strings.Contains(string(b), `"decider_conditions"`) {
		t.Fatalf("structured: %s", b)
	}
}

func TestListToolPassesQuery(t *testing.T) {
	g := &fakeGame{}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_game_blueprints",
		Arguments: map[string]any{"path": "3", "depth": 1, "known": map[string]any{"3": "x"}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotList.Path != "3" || g.gotList.Depth != 1 || g.gotList.Known["3"] != "x" {
		t.Fatalf("query=%+v", g.gotList)
	}
}

func (f *fakeGame) DryRunLibrary(_ context.Context, _ domain.PlayerIndex, ref domain.LibraryRef, _ domain.Position) (domain.DryRunReport, error) {
	f.gotRef = ref
	total, ok := 3, 2
	return domain.DryRunReport{Total: &total, PlaceableCount: &ok,
		Unplaceable:  []domain.UnplaceableGroup{{Name: "laser-turret", Reason: "unknown_entity", Count: 1}},
		MissingItems: map[string]int{}, Source: &domain.LibrarySource{Path: ref.Path, Checksum: "abc"}}, f.err
}

func TestDryRunLibraryIsCompact(t *testing.T) {
	g := &fakeGame{}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "dry_run",
		Arguments: map[string]any{"player_index": 1, "origin": map[string]any{"x": 1, "y": 2}, "library_path": "3/2", "expected_checksum": "abc"}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotRef.Path != "3/2" || g.gotRef.ExpectedChecksum != "abc" {
		t.Fatalf("ref=%+v", g.gotRef)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var got map[string]any
	json.Unmarshal(b, &got)
	if _, ok := got["results"]; ok {
		t.Fatalf("per-entity results in library dry_run: %s", b)
	}
	for _, k := range []string{"total", "placeable_count", "unplaceable", "missing_items", "source"} {
		if _, ok := got[k]; !ok {
			t.Fatalf("missing %s: %s", k, b)
		}
	}
}

func TestInspectEntitiesRequiresExactlyOne(t *testing.T) {
	area := map[string]any{"left_top": map[string]any{"x": 0, "y": 0}, "right_bottom": map[string]any{"x": 8, "y": 8}}
	ent := []any{map[string]any{"name": "inserter", "position": map[string]any{"x": 1, "y": 1}}}
	for name, args := range map[string]map[string]any{
		"both":    {"player_index": 1, "entities": ent, "area": area},
		"neither": {"player_index": 1},
	} {
		res, err := connect(t, &fakeGame{}).CallTool(context.Background(), &mcp.CallToolParams{Name: "inspect_entities", Arguments: args})
		if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "exactly one") {
			t.Fatalf("%s: err=%v res=%+v", name, err, res)
		}
	}
}

func TestInspectEntitiesPassesQuery(t *testing.T) {
	g := &fakeGame{}
	res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "inspect_entities", Arguments: map[string]any{
		"player_index": 1, "include": []any{"status", "train"},
		"entities": []any{map[string]any{"name": "inserter", "position": map[string]any{"x": 1, "y": 2}}}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	q := g.gotInspectEnt
	if len(q.Targets) != 1 || q.Targets[0].Position.Y != 2 || q.Area != nil || len(q.Include) != 2 || q.Include[1] != "train" {
		t.Fatalf("query: %+v", q)
	}
}

func TestSelectedTool(t *testing.T) {
	res, err := connect(t, &fakeGame{}).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_selected", Arguments: map[string]any{"player_index": 1}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"selected":{`) || !strings.Contains(string(b), `"name":"inserter"`) {
		t.Fatalf("structured: %s", b)
	}
}

func TestTrainToolsPassQueries(t *testing.T) {
	g := &fakeGame{}
	c := connect(t, g)
	res, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_trains", Arguments: map[string]any{
		"player_index": 1, "station": "Iron Drop", "state": "no_path", "limit": 5}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotTrains != (domain.TrainQuery{Station: "Iron Drop", State: "no_path", Limit: 5}) {
		t.Fatalf("trains query: %+v", g.gotTrains)
	}
	b, _ := json.Marshal(res.StructuredContent)
	// The zero speed and manual_mode are the diagnosis: they must be present.
	if !strings.Contains(string(b), `"speed":0`) || !strings.Contains(string(b), `"manual_mode":false`) {
		t.Fatalf("structured: %s", b)
	}
	res, err = c.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_train_stops", Arguments: map[string]any{
		"player_index": 1, "name": "Iron Drop", "limit": 7}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotStops != (domain.StopQuery{Name: "Iron Drop", Limit: 7}) {
		t.Fatalf("stops query: %+v", g.gotStops)
	}
	b, _ = json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"incoming":[]`) || !strings.Contains(string(b), `"trains_count":0`) {
		t.Fatalf("structured: %s", b)
	}
}

func TestGetVersionTool(t *testing.T) {
	call := func(g *fakeGame) string {
		res, err := connect(t, g).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_version"})
		if err != nil || res.IsError {
			t.Fatalf("err=%v res=%+v", err, res)
		}
		b, _ := json.Marshal(res.StructuredContent)
		return string(b)
	}
	want := `{"game":"2.0.55","mod":"0.1.0","server":"` + Version + `","space_age":true}`
	if got := call(&fakeGame{}); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	got := call(&fakeGame{err: errors.New("rcon down")})
	if got != `{"error":"rcon down","server":"`+Version+`"}` {
		t.Fatalf("unreachable: %s", got)
	}
}

func TestInstructionsStartWithVersion(t *testing.T) {
	if got := Instructions(Options{}); !strings.HasPrefix(got, "factorio-mcp v"+Version+"\n") {
		t.Fatalf("instructions start: %.60q", got)
	}
}

func TestListMapTagsTool(t *testing.T) {
	g := &fakeGame{}
	c := connect(t, g)
	res, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_map_tags", Arguments: map[string]any{
		"player_index": 1, "text": "mine",
		"area": map[string]any{"left_top": map[string]any{"x": 0, "y": 0}, "right_bottom": map[string]any{"x": 10, "y": 10}}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotTags.Text != "mine" || g.gotTags.Area == nil || g.gotTags.Area.RightBottom.X != 10 {
		t.Fatalf("tag query: %+v", g.gotTags)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"tags":[]`) || !strings.Contains(string(b), `"truncated":false`) {
		t.Fatalf("structured: %s", b)
	}
	if _, err = c.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_map_tags", Arguments: map[string]any{"player_index": 1}}); err != nil {
		t.Fatal(err)
	}
	if g.gotTags.Area != nil || g.gotTags.Text != "" {
		t.Fatalf("empty query: %+v", g.gotTags)
	}
}

func TestCircuitAndElectricTools(t *testing.T) {
	g := &fakeGame{}
	c := connect(t, g)
	res, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: "trace_circuit_network", Arguments: map[string]any{
		"player_index": 1, "wire": "green", "connector": "combinator_input",
		"entity": map[string]any{"name": "arithmetic-combinator", "position": map[string]any{"x": 2, "y": 3}}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	want := domain.CircuitQuery{Entity: domain.Target{Name: "arithmetic-combinator", Position: domain.Position{X: 2, Y: 3}},
		Wire: "green", Connector: "combinator_input"}
	if g.gotCircuit != want {
		t.Fatalf("circuit query: %+v", g.gotCircuit)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"signals":{}`) || !strings.Contains(string(b), `"members":[]`) || !strings.Contains(string(b), `"truncated":false`) {
		t.Fatalf("structured: %s", b)
	}
	res, err = c.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_electric_networks", Arguments: map[string]any{
		"player_index": 1,
		"area":         map[string]any{"left_top": map[string]any{"x": 0, "y": 0}, "right_bottom": map[string]any{"x": 64, "y": 32}}}})
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if g.gotElectric.RightBottom.X != 64 {
		t.Fatalf("area: %+v", g.gotElectric)
	}
	b, _ = json.Marshal(res.StructuredContent)
	// Zero production and consumption are the diagnosis of a dead grid: they must be present.
	if !strings.Contains(string(b), `"production_kw":0`) || !strings.Contains(string(b), `"consumption_kw":0`) || !strings.Contains(string(b), `"uncharted":false`) {
		t.Fatalf("structured: %s", b)
	}
}
