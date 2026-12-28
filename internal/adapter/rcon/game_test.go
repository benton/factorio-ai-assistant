package rcon

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"

	"bentonroberts.com/factorio/mcp/contract"
	"bentonroberts.com/factorio/mcp/internal/domain"
)

type fakeExec struct {
	replies []string
	got     []string
}

func (f *fakeExec) Execute(_ context.Context, cmd string) (string, error) {
	f.got = append(f.got, cmd)
	r := f.replies[0]
	if len(f.replies) > 1 {
		f.replies = f.replies[1:]
	}
	return r, nil
}

var cmdRE = regexp.MustCompile(`^/sc rcon\.print\(remote\.call\("factorio_mcp", "(\w+)", \[(=*)\[(.*)\](=*)\]\)\)$`)

// call drives the Game method matching a fixture's function, from its request.
func call(g *Game, fn string, req json.RawMessage) (any, error) {
	ctx := context.Background()
	var r struct {
		PlayerIndex domain.PlayerIndex `json:"player_index"`
		Surface     string             `json:"surface"`
		Area        domain.Area        `json:"area"`
		Name, Type  string
		Limit       int                           `json:"limit"`
		Origin      domain.Position               `json:"origin"`
		Entities    []domain.Entity               `json:"entities"`
		BP          string                        `json:"blueprint_string"`
		Allow       []string                      `json:"allow"`
		Direction   domain.Direction              `json:"direction"`
		PlacementID domain.PlacementID            `json:"placement_id"`
		SinceID     int64                         `json:"since_id"`
		Text        string                        `json:"text"`
		To          *domain.PlayerIndex           `json:"-"`
		Path        domain.LibraryPath            `json:"path"`
		Paths       []domain.LibraryPath          `json:"paths"`
		Depth       int                           `json:"depth"`
		Detail      domain.InspectDetail          `json:"detail"`
		Offset      int                           `json:"offset"`
		Known       map[domain.LibraryPath]string `json:"known"`
		LibraryPath domain.LibraryPath            `json:"library_path"`
		Expected    string                        `json:"expected_checksum"`
		Cursor      bool                          `json:"cursor"`
	}
	if err := json.Unmarshal(req, &r); err != nil {
		return nil, err
	}
	g.WithPlaceAllow(r.Allow).WithBotName(r.Name) // say sends the bot name as "name"
	ref := domain.LibraryRef{Path: r.LibraryPath, ExpectedChecksum: r.Expected}
	if r.LibraryPath != "" {
		switch fn {
		case "dry_run":
			return g.DryRunLibrary(ctx, r.PlayerIndex, ref, r.Origin)
		case "put_in_cursor":
			return g.PutLibraryInCursor(ctx, r.PlayerIndex, ref)
		case "place_blueprint":
			return g.PlaceLibraryBlueprint(ctx, r.PlayerIndex, ref, r.Origin, r.Direction)
		case "export_blueprint":
			return g.ExportBlueprint(ctx, r.PlayerIndex, &ref)
		}
	}
	if r.BP != "" {
		switch fn {
		case "dry_run":
			return g.DryRunString(ctx, r.PlayerIndex, r.BP, r.Origin)
		case "place_blueprint":
			return g.PlaceString(ctx, r.PlayerIndex, r.BP, r.Origin, r.Direction)
		}
	}
	switch fn {
	case "mark_for_deconstruction", "cancel_deconstruction":
		targets := make([]domain.Target, len(r.Entities))
		for i, e := range r.Entities {
			targets[i] = domain.Target{Name: e.Name, Position: e.Position}
		}
		f := g.MarkForDeconstruction
		key := "marked"
		if fn == "cancel_deconstruction" {
			f, key = g.CancelDeconstruction, "cancelled"
		}
		d, err := f(ctx, r.PlayerIndex, targets)
		return map[string]any{key: d.Count, "skipped": d.Skipped}, err
	case "list_game_blueprints":
		return g.ListLibrary(ctx, domain.LibraryQuery{Path: r.Path, Depth: r.Depth, Known: r.Known})
	case "inspect_game_blueprints":
		return g.InspectBlueprints(ctx, domain.InspectQuery{Paths: r.Paths, Detail: r.Detail, Limit: r.Limit, Offset: r.Offset, Known: r.Known})
	case "poll_chat":
		return g.PollChat(ctx, r.SinceID, r.Limit)
	case "say":
		var to *domain.PlayerIndex
		if r.PlayerIndex != 0 {
			to = &r.PlayerIndex
		}
		return struct{}{}, g.Say(ctx, r.Text, to)
	case "place_blueprint":
		return g.PlaceBlueprint(ctx, r.PlayerIndex, domain.Blueprint{Entities: r.Entities}, r.Origin, r.Direction)
	case "clear_placement":
		n, err := g.ClearPlacement(ctx, r.PlayerIndex, r.PlacementID)
		return map[string]int{"removed": n}, err
	case "get_stats":
		return g.Stats(ctx)
	case "get_summary":
		return g.Summary(ctx, r.PlayerIndex, domain.SummaryQuery{Surface: r.Surface})
	case "find_entities":
		return g.FindEntities(ctx, r.PlayerIndex, domain.EntityQuery{Area: r.Area, Name: r.Name, Type: r.Type, Limit: r.Limit})
	case "machine_status":
		return g.MachineStatus(ctx, r.PlayerIndex, domain.MachineQuery{Area: r.Area, Name: r.Name, Type: r.Type})
	case "inspect_entities":
		var extra struct {
			Area    *domain.Area   `json:"area"`
			Include []domain.Facet `json:"include"`
		}
		json.Unmarshal(req, &extra)
		targets := make([]domain.Target, len(r.Entities))
		for i, e := range r.Entities {
			targets[i] = domain.Target{Name: e.Name, Position: e.Position}
		}
		return g.InspectEntities(ctx, r.PlayerIndex, domain.InspectEntitiesQuery{Targets: targets, Area: extra.Area,
			Name: r.Name, Type: r.Type, Limit: r.Limit, Include: extra.Include})
	case "list_trains":
		var extra struct{ Station, State string }
		json.Unmarshal(req, &extra)
		return g.ListTrains(ctx, r.PlayerIndex, domain.TrainQuery{Station: extra.Station, State: extra.State, Limit: r.Limit})
	case "list_train_stops":
		return g.ListTrainStops(ctx, r.PlayerIndex, domain.StopQuery{Name: r.Name, Limit: r.Limit})
	case "list_map_tags":
		var extra struct{ Area *domain.Area }
		json.Unmarshal(req, &extra)
		return g.ListMapTags(ctx, r.PlayerIndex, domain.TagQuery{Area: extra.Area, Text: r.Text})
	case "trace_circuit_network":
		var extra struct {
			Entity    domain.Target
			Wire      string
			Connector string
		}
		json.Unmarshal(req, &extra)
		return g.TraceCircuit(ctx, r.PlayerIndex, domain.CircuitQuery{Entity: extra.Entity, Wire: extra.Wire, Connector: extra.Connector})
	case "list_electric_networks":
		return g.ElectricNetworks(ctx, r.PlayerIndex, r.Area)
	case "get_selected":
		return g.Selected(ctx, r.PlayerIndex)
	case "get_version":
		return g.Version(ctx)
	case "get_inventory":
		return g.Inventory(ctx, r.PlayerIndex)
	case "dry_run":
		return g.DryRun(ctx, r.PlayerIndex, domain.Blueprint{Entities: r.Entities}, r.Origin)
	case "export_blueprint":
		return g.ExportBlueprint(ctx, r.PlayerIndex, nil)
	case "put_in_cursor":
		n, err := g.putString(ctx, r.PlayerIndex, r.BP)
		return map[string]int{"entity_count": n}, err
	}
	return nil, errors.New("unknown function " + fn)
}

// TestGoContract checks each fixture from the Go side: the command built from
// the request, and the domain value or typed error decoded from the response.
func TestGoContract(t *testing.T) {
	fixtures, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		t.Run(f.Function+"/"+f.Case, func(t *testing.T) {
			// The bad_request fixture is a request the typed adapter cannot build; Go sends a valid area.
			if f.Case == "bad_request" || f.Case == "too_many" || f.Case == "too_many_targets" || f.Case == "bad_facet" || f.Case == "bad_limit" || f.Case == "library_and_entities" || f.Case == "both_sources" {
				t.Skip("request not expressible through GamePort")
			}
			ex := &fakeExec{replies: []string{string(f.Response)}}
			got, err := call(NewGame(ex), f.Function, f.Request)

			m := cmdRE.FindStringSubmatch(ex.got[0])
			if m == nil || m[1] != f.Function || m[2] != m[4] {
				t.Fatalf("command %q", ex.got[0])
			}
			if ok, jerr := contract.EqualJSON(f.Request, []byte(m[3])); jerr != nil || !ok {
				t.Errorf("request mismatch (%v)\nwant %s\n got %s", jerr, f.Request, m[3])
			}

			var env struct {
				V     int
				OK    bool
				Data  json.RawMessage
				Error struct{ Code string }
			}
			json.Unmarshal(f.Response, &env)
			switch {
			case env.V != ContractVersion:
				if !errors.Is(err, ErrVersionMismatch) {
					t.Fatalf("want version mismatch, got %v", err)
				}
			case !env.OK:
				if !errors.Is(err, &domain.GameError{Code: domain.ErrorCode(env.Error.Code)}) {
					t.Fatalf("want %s, got %v", env.Error.Code, err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				b, _ := json.Marshal(got)
				if ok, _ := contract.EqualJSON(env.Data, b); !ok {
					t.Errorf("data mismatch\nwant %s\n got %s", env.Data, b)
				}
			}
		})
	}
}

func TestRepeatsAchievementWarning(t *testing.T) {
	for _, warning := range []string{
		"", // what 2.1 sends over RCON: the warning itself only shows in the game
		"Using Lua console commands will disable achievements. Please repeat the command to proceed.",
	} {
		ex := &fakeExec{replies: []string{warning, `{"v":2,"ok":true,"data":{"items":{"iron-plate":3}}}`}}
		inv, err := NewGame(ex).Inventory(context.Background(), 1)
		if err != nil || inv.Items["iron-plate"] != 3 || len(ex.got) != 2 || ex.got[0] != ex.got[1] {
			t.Errorf("warning %q: inv=%v err=%v calls=%d", warning, inv, err, len(ex.got))
		}
	}
}

func TestModMissing(t *testing.T) {
	ex := &fakeExec{replies: []string{"Cannot execute command. Error: Unknown interface: factorio_mcp"}}
	if _, err := NewGame(ex).Inventory(context.Background(), 1); !errors.Is(err, ErrModMissing) {
		t.Fatal(err)
	}
}

func TestCommandLongStringLevel(t *testing.T) {
	got := Command("f", []byte(`{"s":"]]"}`))
	if want := `/sc rcon.print(remote.call("factorio_mcp", "f", [=[{"s":"]]"}]=]))`; got != want {
		t.Fatalf("got %s", got)
	}
}

func TestInspectEntitiesRejectsBadQueriesBeforeCalling(t *testing.T) {
	ex := &fakeExec{replies: []string{"unused"}}
	g := NewGame(ex)
	area := &domain.Area{}
	one := []domain.Target{{Name: "inserter"}}
	cases := map[string]domain.InspectEntitiesQuery{
		"neither":   {},
		"both":      {Targets: one, Area: area},
		"too many":  {Targets: make([]domain.Target, 51)},
		"bad limit": {Area: area, Limit: 51},
		"bad facet": {Targets: one, Include: []domain.Facet{"x"}},
	}
	for name, q := range cases {
		if _, err := g.InspectEntities(context.Background(), 1, q); !errors.Is(err, domain.ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(ex.got) != 0 {
		t.Fatalf("called the game: %v", ex.got)
	}
}

func TestTrainLimitsRejectedBeforeCalling(t *testing.T) {
	ex := &fakeExec{replies: []string{"unused"}}
	g := NewGame(ex)
	_, err1 := g.ListTrains(context.Background(), 1, domain.TrainQuery{Limit: 51})
	_, err2 := g.ListTrainStops(context.Background(), 1, domain.StopQuery{Limit: 101})
	for _, err := range []error{err1, err2} {
		if !errors.Is(err, &domain.GameError{Code: domain.CodeBadRequest}) {
			t.Fatalf("want bad_request, got %v", err)
		}
	}
	if len(ex.got) != 0 {
		t.Fatalf("called the game: %v", ex.got)
	}
}
