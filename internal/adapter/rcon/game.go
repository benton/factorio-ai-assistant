// Package rcon implements domain.GamePort by calling the factorio_mcp mod's
// remote interface over RCON.
package rcon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

// ContractVersion is the envelope major this server speaks.
const ContractVersion = 2

// Executor runs one console command and returns what rcon.print wrote.
type Executor interface {
	Execute(ctx context.Context, command string) (string, error)
}

// Transport errors never come from the envelope.
var (
	ErrVersionMismatch = errors.New("contract version mismatch")
	ErrModMissing      = errors.New("factorio_mcp mod is not loaded")
	ErrBadReply        = errors.New("unparseable reply from Factorio")
)

// Game is the GamePort adapter.
type Game struct {
	exec    Executor
	allow   []string
	botName string
}

func NewGame(e Executor) *Game { return &Game{exec: e, allow: []string{}, botName: "Claude"} }

// WithBotName sets the name say prints replies under.
func (g *Game) WithBotName(name string) *Game {
	g.botName = name
	return g
}

// WithPlaceAllow sets the player names, besides in-game admins, who may have
// the bot place and clear ghosts. The mod enforces it.
func (g *Game) WithPlaceAllow(names []string) *Game {
	g.allow = append([]string{}, names...)
	return g
}

var _ domain.GamePort = (*Game)(nil)

// Command builds the /sc command for a remote call, embedding the JSON argument
// in a Lua long string whose level never collides with the payload.
func Command(fn string, argJSON []byte) string {
	eq := ""
	for strings.Contains(string(argJSON), "]"+eq+"]") {
		eq += "="
	}
	return fmt.Sprintf(`/sc rcon.print(remote.call("factorio_mcp", %q, [%s[%s]%s]))`, fn, eq, argJSON, eq)
}

type envelope struct {
	V     int             `json:"v"`
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// call sends args to fn and decodes the envelope's data into out.
func (g *Game) call(ctx context.Context, fn string, args any, out any) error {
	argJSON, err := json.Marshal(args)
	if err != nil {
		return err
	}
	cmd := Command(fn, argJSON)
	reply, err := g.exec.Execute(ctx, cmd)
	// The first Lua command in a save is not run: the game shows a warning about
	// achievements and wants the same command again. Over RCON the reply is then
	// empty; a command that did run always prints an envelope. Repeat it once.
	if err == nil && (strings.TrimSpace(reply) == "" || strings.Contains(reply, "Please repeat the command")) {
		reply, err = g.exec.Execute(ctx, cmd)
	}
	if err != nil {
		return err
	}
	reply = strings.TrimSpace(reply)
	if strings.Contains(reply, "Unknown interface: factorio_mcp") {
		return ErrModMissing
	}
	var env envelope
	if err := json.Unmarshal([]byte(reply), &env); err != nil {
		return fmt.Errorf("%w: %.200s", ErrBadReply, reply)
	}
	if env.V != ContractVersion {
		return fmt.Errorf("%w: mod speaks v%d, server v%d", ErrVersionMismatch, env.V, ContractVersion)
	}
	if !env.OK {
		if env.Error == nil {
			return fmt.Errorf("%w: error envelope without error", ErrBadReply)
		}
		return &domain.GameError{Code: domain.ErrorCode(env.Error.Code), Message: env.Error.Message}
	}
	if out == nil {
		return nil
	}
	data, err := emptyTablesToNull(env.Data)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBadReply, err)
	}
	return json.Unmarshal(data, out)
}

// emptyTablesToNull rewrites every {} and [] to null: Factorio serialises an
// empty Lua table as {} whether it was a list or a map, and null decodes into both.
func emptyTablesToNull(raw json.RawMessage) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	var walk func(any) any
	walk = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			if len(x) == 0 {
				return nil
			}
			for k, e := range x {
				x[k] = walk(e)
			}
		case []any:
			if len(x) == 0 {
				return nil
			}
			for i, e := range x {
				x[i] = walk(e)
			}
		}
		return v
	}
	return json.Marshal(walk(v))
}

type playerArgs struct {
	PlayerIndex domain.PlayerIndex `json:"player_index"`
}

func (g *Game) Summary(ctx context.Context, p domain.PlayerIndex, q domain.SummaryQuery) (domain.Summary, error) {
	args := struct {
		playerArgs
		Surface string `json:"surface,omitempty"`
		Top     int    `json:"top,omitempty"`
	}{playerArgs{p}, q.Surface, q.Top}
	var s domain.Summary
	err := g.call(ctx, "get_summary", args, &s)
	s.Research.Queue = nonNil(s.Research.Queue)
	s.Power = nonNil(s.Power)
	s.Production = nonNil(s.Production)
	return s, err
}

func (g *Game) FindEntities(ctx context.Context, p domain.PlayerIndex, q domain.EntityQuery) (domain.EntityPage, error) {
	args := struct {
		playerArgs
		Area  domain.Area `json:"area"`
		Name  string      `json:"name,omitempty"`
		Type  string      `json:"type,omitempty"`
		Limit int         `json:"limit,omitempty"`
	}{playerArgs{p}, q.Area, q.Name, q.Type, q.Limit}
	var page domain.EntityPage
	err := g.call(ctx, "find_entities", args, &page)
	page.Entities = nonNil(page.Entities)
	return page, err
}

func (g *Game) MachineStatus(ctx context.Context, p domain.PlayerIndex, q domain.MachineQuery) (domain.MachineStatus, error) {
	args := struct {
		playerArgs
		Area domain.Area `json:"area"`
		Name string      `json:"name,omitempty"`
		Type string      `json:"type,omitempty"`
	}{playerArgs{p}, q.Area, q.Name, q.Type}
	var out domain.MachineStatus
	err := g.call(ctx, "machine_status", args, &out)
	out.Counts = nonNilMap(out.Counts)
	return out, err
}

func (g *Game) InspectEntities(ctx context.Context, p domain.PlayerIndex, q domain.InspectEntitiesQuery) (domain.EntityDetails, error) {
	bad := func(format string, a ...any) error {
		return &domain.GameError{Code: domain.CodeBadRequest, Message: fmt.Sprintf(format, a...)}
	}
	if (len(q.Targets) > 0) == (q.Area != nil) {
		return domain.EntityDetails{}, bad("give exactly one of entities or area")
	}
	if len(q.Targets) > domain.MaxInspectEntities {
		return domain.EntityDetails{}, bad("entities must hold 1..%d targets", domain.MaxInspectEntities)
	}
	if q.Limit < 0 || q.Limit > domain.MaxInspectEntities {
		return domain.EntityDetails{}, bad("limit must be 1..%d", domain.MaxInspectEntities)
	}
	for _, f := range q.Include {
		if !slices.Contains(domain.Facets, f) {
			return domain.EntityDetails{}, bad("unknown facet %q; use %s", f, facetList())
		}
	}
	args := struct {
		playerArgs
		Entities []domain.Target `json:"entities,omitempty"`
		Area     *domain.Area    `json:"area,omitempty"`
		Name     string          `json:"name,omitempty"`
		Type     string          `json:"type,omitempty"`
		Limit    int             `json:"limit,omitempty"`
		Include  []domain.Facet  `json:"include,omitempty"`
	}{playerArgs{p}, q.Targets, q.Area, q.Name, q.Type, q.Limit, q.Include}
	var out domain.EntityDetails
	err := g.call(ctx, "inspect_entities", args, &out)
	out.Entities = nonNil(out.Entities)
	out.Networks = nonNilNetworks(out.Networks)
	for i := range out.Entities {
		nonNilInventories(&out.Entities[i])
	}
	return out, err
}

func (g *Game) Selected(ctx context.Context, p domain.PlayerIndex) (domain.Selection, error) {
	var out domain.Selection
	err := g.call(ctx, "get_selected", playerArgs{p}, &out)
	nonNilInventories(out.Selected)
	nonNilInventories(out.Opened)
	out.Networks = nonNilNetworks(out.Networks)
	return out, err
}

func (g *Game) ListTrains(ctx context.Context, p domain.PlayerIndex, q domain.TrainQuery) (domain.TrainPage, error) {
	if q.Limit < 0 || q.Limit > 50 {
		return domain.TrainPage{}, &domain.GameError{Code: domain.CodeBadRequest, Message: "limit must be 1..50"}
	}
	args := struct {
		playerArgs
		Station string `json:"station,omitempty"`
		State   string `json:"state,omitempty"`
		Limit   int    `json:"limit,omitempty"`
	}{playerArgs{p}, q.Station, q.State, q.Limit}
	var out domain.TrainPage
	err := g.call(ctx, "list_trains", args, &out)
	out.Trains = nonNil(out.Trains)
	return out, err
}

func (g *Game) ListTrainStops(ctx context.Context, p domain.PlayerIndex, q domain.StopQuery) (domain.StopPage, error) {
	if q.Limit < 0 || q.Limit > 100 {
		return domain.StopPage{}, &domain.GameError{Code: domain.CodeBadRequest, Message: "limit must be 1..100"}
	}
	args := struct {
		playerArgs
		Name  string `json:"name,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}{playerArgs{p}, q.Name, q.Limit}
	var out domain.StopPage
	err := g.call(ctx, "list_train_stops", args, &out)
	out.Stops = nonNil(out.Stops)
	for i := range out.Stops {
		out.Stops[i].Incoming = nonNil(out.Stops[i].Incoming)
	}
	return out, err
}

func (g *Game) ListMapTags(ctx context.Context, p domain.PlayerIndex, q domain.TagQuery) (domain.TagPage, error) {
	args := struct {
		playerArgs
		Area *domain.Area `json:"area,omitempty"`
		Text string       `json:"text,omitempty"`
	}{playerArgs{p}, q.Area, q.Text}
	var out domain.TagPage
	err := g.call(ctx, "list_map_tags", args, &out)
	out.Tags = nonNil(out.Tags)
	return out, err
}

func (g *Game) TraceCircuit(ctx context.Context, p domain.PlayerIndex, q domain.CircuitQuery) (domain.CircuitTrace, error) {
	args := struct {
		playerArgs
		Entity    domain.Target `json:"entity"`
		Wire      string        `json:"wire"`
		Connector string        `json:"connector,omitempty"`
	}{playerArgs{p}, q.Entity, q.Wire, q.Connector}
	var out domain.CircuitTrace
	err := g.call(ctx, "trace_circuit_network", args, &out)
	out.Signals = nonNilMap(out.Signals)
	out.Members = nonNil(out.Members)
	return out, err
}

func (g *Game) ElectricNetworks(ctx context.Context, p domain.PlayerIndex, area domain.Area) (domain.ElectricPage, error) {
	args := struct {
		playerArgs
		Area domain.Area `json:"area"`
	}{playerArgs{p}, area}
	var out domain.ElectricPage
	err := g.call(ctx, "list_electric_networks", args, &out)
	out.Networks = nonNil(out.Networks)
	for i := range out.Networks {
		out.Networks[i].Examples = nonNil(out.Networks[i].Examples)
	}
	return out, err
}

func facetList() string {
	names := make([]string, len(domain.Facets))
	for i, f := range domain.Facets {
		names[i] = string(f)
	}
	return strings.Join(names, ", ")
}

// nonNilInventories keeps an empty inventory's items as {} rather than null.
func nonNilInventories(d *domain.EntityDetail) {
	if d == nil {
		return
	}
	for k, inv := range d.Inventories {
		inv.Items = nonNilMap(inv.Items)
		d.Inventories[k] = inv
	}
}

// nonNilNetworks keeps each network's signals as {} rather than null, and no networks as {}.
func nonNilNetworks(m map[string]domain.CircuitNetwork) map[string]domain.CircuitNetwork {
	m = nonNilMap(m)
	for k, n := range m {
		n.Signals = nonNilMap(n.Signals)
		m[k] = n
	}
	return m
}

func (g *Game) Inventory(ctx context.Context, p domain.PlayerIndex) (domain.Inventory, error) {
	var inv domain.Inventory
	err := g.call(ctx, "get_inventory", playerArgs{p}, &inv)
	if inv.Items == nil {
		inv.Items = map[string]int{}
	}
	return inv, err
}

func (g *Game) DryRun(ctx context.Context, p domain.PlayerIndex, bp domain.Blueprint, origin domain.Position) (domain.DryRunReport, error) {
	if err := bp.Validate(); err != nil {
		return domain.DryRunReport{}, &domain.GameError{Code: domain.CodeBadRequest, Message: err.Error()}
	}
	args := struct {
		playerArgs
		Origin   domain.Position `json:"origin"`
		Entities []domain.Entity `json:"entities"`
	}{playerArgs{p}, origin, bp.Entities}
	var r domain.DryRunReport
	err := g.call(ctx, "dry_run", args, &r)
	r.Results = nonNil(r.Results)
	if r.MissingItems == nil {
		r.MissingItems = map[string]int{}
	}
	return r, err
}

type libraryArgs struct {
	LibraryPath      domain.LibraryPath `json:"library_path"`
	ExpectedChecksum string             `json:"expected_checksum,omitempty"`
}

func (g *Game) DryRunLibrary(ctx context.Context, p domain.PlayerIndex, ref domain.LibraryRef, origin domain.Position) (domain.DryRunReport, error) {
	args := struct {
		playerArgs
		Origin domain.Position `json:"origin"`
		libraryArgs
	}{playerArgs{p}, origin, libraryArgs{ref.Path, ref.ExpectedChecksum}}
	var r domain.DryRunReport
	err := g.call(ctx, "dry_run", args, &r)
	if r.MissingItems == nil {
		r.MissingItems = map[string]int{}
	}
	return r, err
}

type stringArgs struct {
	BlueprintString string `json:"blueprint_string"`
}

func (g *Game) DryRunString(ctx context.Context, p domain.PlayerIndex, s string, origin domain.Position) (domain.DryRunReport, error) {
	args := struct {
		playerArgs
		Origin domain.Position `json:"origin"`
		stringArgs
	}{playerArgs{p}, origin, stringArgs{s}}
	var r domain.DryRunReport
	err := g.call(ctx, "dry_run", args, &r)
	if r.MissingItems == nil {
		r.MissingItems = map[string]int{}
	}
	return r, err
}

func (g *Game) PlaceString(ctx context.Context, p domain.PlayerIndex, s string, origin domain.Position, dir domain.Direction) (domain.Placement, error) {
	args := struct {
		placeArgs
		Origin    domain.Position  `json:"origin"`
		Direction domain.Direction `json:"direction,omitempty"`
		stringArgs
	}{placeArgs{playerArgs{p}, g.allow}, origin, dir, stringArgs{s}}
	var out domain.Placement
	err := g.call(ctx, "place_blueprint", args, &out)
	out.Skipped = nonNil(out.Skipped)
	return out, err
}

func (g *Game) PutLibraryInCursor(ctx context.Context, p domain.PlayerIndex, ref domain.LibraryRef) (domain.CursorResult, error) {
	args := struct {
		playerArgs
		libraryArgs
	}{playerArgs{p}, libraryArgs{ref.Path, ref.ExpectedChecksum}}
	var out domain.CursorResult
	err := g.call(ctx, "put_in_cursor", args, &out)
	return out, err
}

func (g *Game) PlaceLibraryBlueprint(ctx context.Context, p domain.PlayerIndex, ref domain.LibraryRef, origin domain.Position, dir domain.Direction) (domain.Placement, error) {
	args := struct {
		placeArgs
		Origin    domain.Position  `json:"origin"`
		Direction domain.Direction `json:"direction,omitempty"`
		libraryArgs
	}{placeArgs{playerArgs{p}, g.allow}, origin, dir, libraryArgs{ref.Path, ref.ExpectedChecksum}}
	var out domain.Placement
	err := g.call(ctx, "place_blueprint", args, &out)
	out.Skipped = nonNil(out.Skipped)
	return out, err
}

func (g *Game) PutInCursor(ctx context.Context, p domain.PlayerIndex, bp domain.Blueprint) (int, error) {
	s, err := bp.Encode()
	if err != nil {
		return 0, &domain.GameError{Code: domain.CodeBadRequest, Message: err.Error()}
	}
	return g.putString(ctx, p, s)
}

func (g *Game) ExportBlueprint(ctx context.Context, p domain.PlayerIndex, ref *domain.LibraryRef) (domain.BlueprintExport, error) {
	var out domain.BlueprintExport
	if ref == nil {
		args := struct {
			playerArgs
			Cursor bool `json:"cursor"`
		}{playerArgs{p}, true}
		err := g.call(ctx, "export_blueprint", args, &out)
		return out, err
	}
	args := struct {
		playerArgs
		libraryArgs
	}{playerArgs{p}, libraryArgs{ref.Path, ref.ExpectedChecksum}}
	err := g.call(ctx, "export_blueprint", args, &out)
	return out, err
}

func (g *Game) PutStringInCursor(ctx context.Context, p domain.PlayerIndex, s string) (int, error) {
	return g.putString(ctx, p, s)
}

func (g *Game) putString(ctx context.Context, p domain.PlayerIndex, s string) (int, error) {
	args := struct {
		playerArgs
		BlueprintString string `json:"blueprint_string"`
	}{playerArgs{p}, s}
	var out struct {
		EntityCount int `json:"entity_count"`
	}
	err := g.call(ctx, "put_in_cursor", args, &out)
	return out.EntityCount, err
}

type placeArgs struct {
	playerArgs
	Allow []string `json:"allow"`
}

func (g *Game) PlaceBlueprint(ctx context.Context, p domain.PlayerIndex, bp domain.Blueprint, origin domain.Position, dir domain.Direction) (domain.Placement, error) {
	if err := bp.Validate(); err != nil {
		return domain.Placement{}, &domain.GameError{Code: domain.CodeBadRequest, Message: err.Error()}
	}
	args := struct {
		placeArgs
		Origin    domain.Position  `json:"origin"`
		Direction domain.Direction `json:"direction,omitempty"`
		Entities  []domain.Entity  `json:"entities"`
	}{placeArgs{playerArgs{p}, g.allow}, origin, dir, bp.Entities}
	var out domain.Placement
	err := g.call(ctx, "place_blueprint", args, &out)
	out.Skipped = nonNil(out.Skipped)
	return out, err
}

func (g *Game) ClearPlacement(ctx context.Context, p domain.PlayerIndex, id domain.PlacementID) (int, error) {
	args := struct {
		placeArgs
		PlacementID domain.PlacementID `json:"placement_id"`
	}{placeArgs{playerArgs{p}, g.allow}, id}
	var out struct {
		Removed int `json:"removed"`
	}
	err := g.call(ctx, "clear_placement", args, &out)
	return out.Removed, err
}

func (g *Game) MarkForDeconstruction(ctx context.Context, p domain.PlayerIndex, targets []domain.Target) (domain.Deconstruction, error) {
	var out struct {
		Marked  int                    `json:"marked"`
		Skipped []domain.SkippedTarget `json:"skipped"`
	}
	err := g.decon(ctx, "mark_for_deconstruction", p, targets, &out)
	return domain.Deconstruction{Count: out.Marked, Skipped: nonNil(out.Skipped)}, err
}

func (g *Game) CancelDeconstruction(ctx context.Context, p domain.PlayerIndex, targets []domain.Target) (domain.Deconstruction, error) {
	var out struct {
		Cancelled int                    `json:"cancelled"`
		Skipped   []domain.SkippedTarget `json:"skipped"`
	}
	err := g.decon(ctx, "cancel_deconstruction", p, targets, &out)
	return domain.Deconstruction{Count: out.Cancelled, Skipped: nonNil(out.Skipped)}, err
}

func (g *Game) decon(ctx context.Context, fn string, p domain.PlayerIndex, targets []domain.Target, out any) error {
	if len(targets) == 0 || len(targets) > domain.MaxTargets {
		return &domain.GameError{Code: domain.CodeBadRequest, Message: fmt.Sprintf("entities must hold 1..%d targets", domain.MaxTargets)}
	}
	args := struct {
		placeArgs
		Entities []domain.Target `json:"entities"`
	}{placeArgs{playerArgs{p}, g.allow}, targets}
	return g.call(ctx, fn, args, out)
}

func (g *Game) PollChat(ctx context.Context, sinceID int64, limit int) (domain.ChatPage, error) {
	args := struct {
		SinceID int64 `json:"since_id"`
		Limit   int   `json:"limit,omitempty"`
	}{sinceID, limit}
	var page domain.ChatPage
	err := g.call(ctx, "poll_chat", args, &page)
	page.Messages = nonNil(page.Messages)
	return page, err
}

func (g *Game) Say(ctx context.Context, text string, to *domain.PlayerIndex) error {
	args := struct {
		Text        string              `json:"text"`
		Name        string              `json:"name"`
		PlayerIndex *domain.PlayerIndex `json:"player_index,omitempty"`
	}{text, g.botName, to}
	return g.call(ctx, "say", args, nil)
}

// Stats reads the player force's statistics on every surface (get_stats).
func (g *Game) Version(ctx context.Context) (domain.Version, error) {
	var out struct {
		Game     string `json:"game"`
		Mod      string `json:"mod"`
		SpaceAge bool   `json:"space_age"`
	}
	if err := g.call(ctx, "get_version", struct{}{}, &out); err != nil {
		return domain.Version{}, err
	}
	return domain.Version{Game: out.Game, Mod: out.Mod, SpaceAge: &out.SpaceAge}, nil
}

func (g *Game) Stats(ctx context.Context) (domain.Stats, error) {
	var s domain.Stats
	err := g.call(ctx, "get_stats", struct{}{}, &s)
	s.Surfaces = nonNil(s.Surfaces)
	s.Power = nonNil(s.Power)
	for i := range s.Surfaces {
		x := &s.Surfaces[i]
		x.Items, x.Fluids, x.Pollution = nonNil(x.Items), nonNil(x.Fluids), nonNil(x.Pollution)
		x.Kills, x.Built = nonNilMap(x.Kills), nonNilMap(x.Built)
	}
	for i := range s.Power {
		p := &s.Power[i]
		p.ProductionW, p.ConsumptionW = nonNilMap(p.ProductionW), nonNilMap(p.ConsumptionW)
	}
	return s, err
}

func nonNilMap[V any](m map[string]V) map[string]V {
	if m == nil {
		return map[string]V{}
	}
	return m
}

func (g *Game) ListLibrary(ctx context.Context, q domain.LibraryQuery) (domain.LibraryListing, error) {
	args := struct {
		Path  domain.LibraryPath            `json:"path,omitempty"`
		Depth int                           `json:"depth,omitempty"`
		Known map[domain.LibraryPath]string `json:"known,omitempty"`
	}{q.Path, q.Depth, q.Known}
	var out domain.LibraryListing
	err := g.call(ctx, "list_game_blueprints", args, &out)
	out.Root.Children = nonNil(out.Root.Children)
	return out, err
}

func (g *Game) InspectBlueprints(ctx context.Context, q domain.InspectQuery) (domain.InspectResult, error) {
	if len(q.Paths) == 0 || len(q.Paths) > domain.MaxInspectPaths {
		return domain.InspectResult{}, &domain.GameError{Code: domain.CodeBadRequest, Message: fmt.Sprintf("paths must hold 1..%d entries", domain.MaxInspectPaths)}
	}
	if q.Limit < 0 || q.Limit > domain.MaxInspectLimit || q.Offset < 0 {
		return domain.InspectResult{}, &domain.GameError{Code: domain.CodeBadRequest, Message: fmt.Sprintf("limit must be 0..%d and offset >= 0", domain.MaxInspectLimit)}
	}
	if q.Detail == "" {
		q.Detail = "summary"
	}
	args := struct {
		Paths  []domain.LibraryPath          `json:"paths"`
		Detail domain.InspectDetail          `json:"detail"`
		Limit  int                           `json:"limit,omitempty"`
		Offset int                           `json:"offset,omitempty"`
		Known  map[domain.LibraryPath]string `json:"known,omitempty"`
	}{q.Paths, q.Detail, q.Limit, q.Offset, q.Known}
	var out domain.InspectResult
	err := g.call(ctx, "inspect_game_blueprints", args, &out)
	for i := range out.Results {
		if s := out.Results[i].Summary; s != nil && s.EntityCounts == nil {
			s.EntityCounts = map[string]int{}
		}
	}
	out.Results = nonNil(out.Results)
	return out, err
}

// nonNil keeps empty lists as [] rather than null in MCP output.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
