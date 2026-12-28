// Package domain holds the Factorio MCP value objects and the GamePort. It has
// no RCON or MCP imports; adapters depend on it.
package domain

import (
	"context"
	"encoding/json"
	"fmt"
)

// PlayerIndex is Factorio's 1-based LuaPlayer.index.
type PlayerIndex int

// Position is in tile coordinates.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Direction is a 16-way defines.direction value (Factorio 2.x).
type Direction int

const (
	North Direction = 0
	East  Direction = 4
	South Direction = 8
	West  Direction = 12
)

// Valid reports whether d is one of the 16 directions.
func (d Direction) Valid() bool { return d >= 0 && d < 16 }

// Area is an axis-aligned box in tile coordinates.
type Area struct {
	LeftTop     Position `json:"left_top"`
	RightBottom Position `json:"right_bottom"`
}

// Entity is one entity of a design, positioned relative to the design origin.
type Entity struct {
	Name      string    `json:"name" jsonschema:"entity prototype name, e.g. transport-belt"`
	Position  Position  `json:"position" jsonschema:"tile position relative to the origin; centre of the entity"`
	Direction Direction `json:"direction,omitempty" jsonschema:"16-way direction: north 0, east 4, south 8, west 12"`
}

// EntityQuery bounds a find_entities call.
type EntityQuery struct {
	Area  Area
	Name  string
	Type  string
	Limit int
}

// MachineQuery bounds a machine_status call. With neither Name nor Type the
// mod counts its default list of machine types.
type MachineQuery struct {
	Area Area
	Name string
	Type string
}

// MachineStatus counts the machines of an area by name and status.
type MachineStatus struct {
	Counts    map[string]map[string]int        `json:"counts" jsonschema:"machine name to status name to count"`
	Examples  map[string]map[string][]Position `json:"examples,omitempty" jsonschema:"machine name to non-working status to at most 3 positions"`
	Recipes   map[string]map[string]int        `json:"recipes,omitempty" jsonschema:"machine name to recipe (name@quality when not normal) to count"`
	Scanned   int                              `json:"scanned"`
	Truncated bool                             `json:"truncated" jsonschema:"more than 5000 machines matched; the counts cover the first 5000"`
	Uncharted bool                             `json:"uncharted" jsonschema:"part of the area is uncharted and was not scanned"`
}

// Facet names one slice of an entity's state for inspect_entities.
type Facet string

// Facets lists every facet inspect_entities knows, in report order.
var Facets = []Facet{"status", "recipe", "inventories", "fluids", "circuit", "power", "train", "settings"}

// MaxInspectEntities caps the targets of one inspect_entities call and the limit of its area mode.
const MaxInspectEntities = 50

// EntityRef identifies an entity; Name and Position address it in other tools.
type EntityRef struct {
	UnitNumber int64    `json:"unit_number,omitempty"`
	Name       string   `json:"name"`
	Type       string   `json:"type,omitempty"`
	Position   Position `json:"position"`
}

// InspectEntitiesQuery selects entities by Targets or by Area (exactly one),
// and the Facets to report (all that apply when Include is empty).
type InspectEntitiesQuery struct {
	Targets []Target
	Area    *Area
	Name    string
	Type    string
	Limit   int
	Include []Facet
}

type RecipeState struct {
	Recipe           string  `json:"recipe,omitempty" jsonschema:"recipe name, with @quality when not normal"`
	Progress         float64 `json:"progress,omitempty" jsonschema:"crafting progress 0..1; omitted at 0"`
	ProductsFinished int     `json:"products_finished,omitempty" jsonschema:"omitted at 0"`
	Previous         string  `json:"previous,omitempty" jsonschema:"a furnace's previous recipe, name[@quality]"`
}

type InventoryState struct {
	Items     map[string]int `json:"items" jsonschema:"item name (name@quality when not normal) to count"`
	Slots     int            `json:"slots,omitempty" jsonschema:"slot count, only for inventories with a bar (chests, wagons)"`
	Free      *int           `json:"free,omitempty" jsonschema:"empty slots not blocked by the bar; 0 means full"`
	Bar       *int           `json:"bar,omitempty" jsonschema:"first slot blocked by the inventory bar; omitted when no bar is set"`
	Truncated bool           `json:"truncated,omitempty" jsonschema:"more than 200 distinct items; the rest are left out"`
}

// CircuitNetwork is one circuit network's signals, reported once per call in the result's networks.
type CircuitNetwork struct {
	Signals   map[string]int `json:"signals" jsonschema:"signal to value: items by name[@quality], others as type:name, e.g. virtual:signal-A"`
	Truncated bool           `json:"truncated,omitempty" jsonschema:"more than 200 distinct signals; the rest are left out"`
}

type PowerState struct {
	NetworkID int      `json:"network_id,omitempty"`
	Connected bool     `json:"connected"`
	Buffer    float64  `json:"buffer_j,omitempty" jsonschema:"electric buffer capacity in joules"`
	Energy    *float64 `json:"energy_j,omitempty" jsonschema:"stored energy in joules; present with a buffer, 0 means empty"`
}

type TrainRef struct {
	ID    int    `json:"id"`
	State string `json:"state" jsonschema:"train state name, e.g. wait_station, on_the_path"`
}

// EntityDetail is one inspected entity. Only the facets that apply are set.
type EntityDetail struct {
	EntityRef
	Force       string                    `json:"force,omitempty" jsonschema:"set only for another force's entity; nothing below is reported then"`
	Error       *ItemError                `json:"error,omitempty" jsonschema:"not_found or not_visible for a target that could not be inspected"`
	Status      string                    `json:"status,omitempty" jsonschema:"entity status name, e.g. working, no_power, item_ingredient_shortage"`
	Health      float64                   `json:"health,omitempty" jsonschema:"only when damaged"`
	Quality     string                    `json:"quality,omitempty" jsonschema:"only when not normal"`
	Recipe      *RecipeState              `json:"recipe,omitempty"`
	Inventories map[string]InventoryState `json:"inventories,omitempty" jsonschema:"by inventory name (e.g. crafter_input, chest), else its index; empty machine inventories are left out"`
	Fluids      map[string]float64        `json:"fluids,omitempty" jsonschema:"fluid name to amount"`
	Circuit     map[string]int            `json:"circuit,omitempty" jsonschema:"connector (circuit_red, circuit_green, combinator_input_red, combinator_output_green, ...) to circuit network id; the signals are in the result's networks"`
	Power       *PowerState               `json:"power,omitempty"`
	Train       *TrainRef                 `json:"train,omitempty" jsonschema:"for locomotives and wagons"`
	Settings    string                    `json:"settings,omitempty" jsonschema:"only when include names settings: recipe, combinator logic, constant signals, filters, requests, modules and enable condition, in the same words query_blueprint uses"`
}

// EntityDetails is an inspect_entities result.
type EntityDetails struct {
	Entities          []EntityDetail            `json:"entities" jsonschema:"in request order for targets, scan order for an area"`
	Networks          map[string]CircuitNetwork `json:"networks" jsonschema:"circuit network id (as a string) to its signals, once per network however many entities and connectors are on it; at most 20 networks per call"`
	NetworksTruncated bool                      `json:"networks_truncated,omitempty" jsonschema:"more than 20 distinct circuit networks; the extra ones have a network_id on the entity but no entry in networks"`
	BudgetExhausted   bool                      `json:"budget_exhausted,omitempty" jsonschema:"the call's 1500-key budget for inventory items, fluids and signals ran out: later keys were dropped (truncated is set on the inventory or network concerned); inspect fewer entities or pick facets"`
	Truncated         bool                      `json:"truncated" jsonschema:"area mode: more entities matched than limit"`
	Uncharted         bool                      `json:"uncharted" jsonschema:"area mode: part of the area is uncharted and was not scanned"`
}

// Selection is what a player is pointing at and has open.
type Selection struct {
	Position          Position                  `json:"position" jsonschema:"the player's position"`
	Surface           string                    `json:"surface"`
	Selected          *EntityDetail             `json:"selected,omitempty" jsonschema:"the entity under the cursor"`
	Opened            *EntityDetail             `json:"opened,omitempty" jsonschema:"the entity whose GUI is open"`
	Networks          map[string]CircuitNetwork `json:"networks" jsonschema:"circuit network id (as a string) to its signals, as in inspect_entities"`
	NetworksTruncated bool                      `json:"networks_truncated,omitempty" jsonschema:"more than 20 distinct circuit networks; the extra ones have no entry in networks"`
	BudgetExhausted   bool                      `json:"budget_exhausted,omitempty" jsonschema:"the 1500-key budget for inventory items, fluids and signals ran out: later keys were dropped; inspect fewer entities or pick facets"`
}

// TrainQuery filters list_trains: Station matches a schedule stop or the current stop, State a train state name.
type TrainQuery struct {
	Station, State string
	Limit          int
}

// Schedule is a train's stop list; rail-only records appear as "(rail)". Current is the 1-based index of the active record.
type Schedule struct {
	Stations  []string `json:"stations" jsonschema:"stop names in schedule order (at most 50); a record without a stop is (rail)"`
	Current   int      `json:"current" jsonschema:"1-based index of the record the train is working on; may exceed the listed stations when truncated"`
	Truncated bool     `json:"truncated,omitempty" jsonschema:"more than 50 records; the rest are left out"`
}

// Train is one train of the player's force on the player's surface.
type Train struct {
	ID          int                `json:"id" jsonschema:"train id, as in inspect_entities' train facet and train stops' incoming and stopped_train"`
	State       string             `json:"state" jsonschema:"on_the_path, path_lost, no_schedule, no_path, arrive_signal, wait_signal, arrive_station, wait_station, manual_control_stop, manual_control or destination_full"`
	ManualMode  bool               `json:"manual_mode"`
	Speed       float64            `json:"speed" jsonschema:"signed, in tiles per tick; 0 means stationary"`
	Station     string             `json:"station,omitempty" jsonschema:"the stop it is stopped at, if any"`
	PathEndStop string             `json:"path_end_stop,omitempty" jsonschema:"the stop it is heading to, if any"`
	Schedule    *Schedule          `json:"schedule,omitempty" jsonschema:"omitted when the train has no schedule"`
	Locomotives int                `json:"locomotives"`
	CargoWagons int                `json:"cargo_wagons"`
	FluidWagons int                `json:"fluid_wagons"`
	Position    Position           `json:"position" jsonschema:"front of the train; feed to find_entities or inspect_entities"`
	Group       string             `json:"group,omitempty" jsonschema:"train group name, if any"`
	Cargo       map[string]int     `json:"cargo,omitempty" jsonschema:"item name (name@quality when not normal) to count; at most 200 items"`
	Fluids      map[string]float64 `json:"fluids,omitempty" jsonschema:"fluid name to amount"`
}

// TrainPage is a list_trains result, sorted by train id.
type TrainPage struct {
	Trains    []Train `json:"trains"`
	Truncated bool    `json:"truncated" jsonschema:"more trains matched than limit"`
}

// StopQuery filters list_train_stops by exact stop name.
type StopQuery struct {
	Name  string
	Limit int
}

// TrainStop is one train stop of the player's force on the player's surface.
type TrainStop struct {
	EntityRef
	BackerName  string `json:"backer_name" jsonschema:"the stop's name"`
	TrainsLimit *int   `json:"trains_limit,omitempty" jsonschema:"omitted when no limit is set; 0 means no train may be sent"`
	TrainsCount int    `json:"trains_count" jsonschema:"trains headed here or stopped here, counted against the limit"`
	Incoming    []int  `json:"incoming" jsonschema:"ids of trains with this stop as their destination (at most 20)"`
	Stopped     *int   `json:"stopped_train,omitempty" jsonschema:"id of the train stopped here"`
	Status      string `json:"status,omitempty" jsonschema:"entity status name, e.g. working, disabled_by_control_behavior"`
}

// StopPage is a list_train_stops result, sorted by name then unit number.
type StopPage struct {
	Stops     []TrainStop `json:"stops"`
	Truncated bool        `json:"truncated" jsonschema:"more stops matched than limit"`
}

// TagQuery filters list_map_tags: Area limits by position, Text is a case-insensitive substring of the tag text.
type TagQuery struct {
	Area *Area
	Text string
}

// MapTag is one map tag (pin) of the player's force.
type MapTag struct {
	TagNumber int      `json:"tag_number" jsonschema:"the tag's number; tags are sorted by it"`
	Position  Position `json:"position"`
	Text      string   `json:"text,omitempty" jsonschema:"the tag's label; omitted when empty"`
	Icon      string   `json:"icon,omitempty" jsonschema:"icon signal: item name, or type:name for other signals such as virtual:signal-A"`
	LastUser  string   `json:"last_user,omitempty" jsonschema:"name of the player who last edited the tag"`
}

// TagPage is a list_map_tags result.
type TagPage struct {
	Tags      []MapTag `json:"tags"`
	Truncated bool     `json:"truncated" jsonschema:"more than 200 tags matched"`
}

// CircuitQuery names the entity and wire to trace. Connector is circuit, combinator_input or
// combinator_output; empty means circuit, or combinator_output for a combinator.
type CircuitQuery struct {
	Entity    Target
	Wire      string
	Connector string
}

// CircuitMember is one connector on a traced network.
type CircuitMember struct {
	EntityRef
	Connector string `json:"connector" jsonschema:"which connector of the entity is on the network: circuit_red, circuit_green, combinator_input_red, combinator_output_green, ..."`
}

// CircuitTrace is one wire's network as seen from the start entity, members in breadth-first order from it.
type CircuitTrace struct {
	NetworkID int             `json:"network_id,omitempty" jsonschema:"circuit network id, as in inspect_entities' circuit facet; omitted when the connector has no wires"`
	Signals   map[string]int  `json:"signals" jsonschema:"current signals: item name, or type:name (virtual:signal-A, fluid:water); name@quality when not normal; at most 200"`
	Members   []CircuitMember `json:"members" jsonschema:"entities on the network, the start first; at most 300"`
	Hidden    int             `json:"hidden,omitempty" jsonschema:"connectors on the network that belong to another force or lie in uncharted chunks: counted, not described"`
	Truncated bool            `json:"truncated" jsonschema:"members, walk length or signals hit a cap"`
}

// ElectricNetwork is one electric network among the poles of an area.
type ElectricNetwork struct {
	NetworkID     int         `json:"network_id" jsonschema:"electric network id, as in inspect_entities' power facet and get_summary's power"`
	Poles         int         `json:"poles" jsonschema:"poles of this network inside the area"`
	Bounds        Area        `json:"bounds" jsonschema:"smallest box holding those poles"`
	Examples      []EntityRef `json:"examples" jsonschema:"up to 5 poles; pass to inspect_entities"`
	ProductionKW  float64     `json:"production_kw" jsonschema:"whole-network production, one-minute average"`
	ConsumptionKW float64     `json:"consumption_kw" jsonschema:"whole-network consumption, one-minute average"`
}

// ElectricPage is a list_electric_networks result, sorted by network id.
type ElectricPage struct {
	Networks  []ElectricNetwork `json:"networks"`
	Truncated bool              `json:"truncated" jsonschema:"more than 5000 poles or 100 networks"`
	Uncharted bool              `json:"uncharted" jsonschema:"part of the area is uncharted and was skipped"`
}

// FoundEntity is an entity on the map.
type FoundEntity struct {
	UnitNumber int64     `json:"unit_number,omitempty"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Position   Position  `json:"position"`
	Direction  Direction `json:"direction"`
}

// EntityPage lists entities in charted chunks only; Uncharted reports that part
// of the area has not been charted by the player's force and was not searched.
type EntityPage struct {
	Entities  []FoundEntity `json:"entities"`
	Truncated bool          `json:"truncated"`
	Uncharted bool          `json:"uncharted"`
}

// SummaryQuery selects the surface (empty: the player's own) and how many item rows.
type SummaryQuery struct {
	Surface string
	Top     int
}

type Research struct {
	Current  string   `json:"current,omitempty"`
	Progress float64  `json:"progress"`
	Queue    []string `json:"queue"`
}

type PowerNetwork struct {
	NetworkID     int     `json:"network_id"`
	ProductionKW  float64 `json:"production_kw"`
	ConsumptionKW float64 `json:"consumption_kw"`
}

type ItemRate struct {
	Name           string  `json:"name"`
	ProducedPerMin float64 `json:"produced_per_min"`
	ConsumedPerMin float64 `json:"consumed_per_min"`
}

type Summary struct {
	Surface    string         `json:"surface"`
	Research   Research       `json:"research"`
	Power      []PowerNetwork `json:"power"`
	Production []ItemRate     `json:"production"`
}

type ItemStack struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Inventory is the character's main inventory by item name (non-normal quality
// keyed name@quality), plus the cursor stack.
type Inventory struct {
	Items  map[string]int `json:"items"`
	Cursor *ItemStack     `json:"cursor,omitempty"`
}

type PlacementCheck struct {
	Index     int    `json:"index"`
	Placeable bool   `json:"placeable"`
	Reason    string `json:"reason,omitempty"`
}

// DryRunReport is a dry_run result. A design gets one Results entry per entity;
// a library blueprint (Source set) gets Total and PlaceableCount instead, with
// the unplaceable entities grouped by name and reason.
type DryRunReport struct {
	Results        []PlacementCheck   `json:"results,omitempty"`
	Total          *int               `json:"total,omitempty"`
	PlaceableCount *int               `json:"placeable_count,omitempty"`
	Unplaceable    []UnplaceableGroup `json:"unplaceable,omitempty"`
	MissingItems   map[string]int     `json:"missing_items"`
	Source         *LibrarySource     `json:"source,omitempty"`
}

// UnplaceableGroup counts a library blueprint's entities of one name that cannot be placed for one reason.
type UnplaceableGroup struct {
	Name   string `json:"name"`
	Reason string `json:"reason" jsonschema:"unknown_entity, out_of_map or collision"`
	Count  int    `json:"count"`
}

// GamePort is one method per remote function of the mod.
type GamePort interface {
	Summary(ctx context.Context, p PlayerIndex, q SummaryQuery) (Summary, error)
	FindEntities(ctx context.Context, p PlayerIndex, q EntityQuery) (EntityPage, error)
	MachineStatus(ctx context.Context, p PlayerIndex, q MachineQuery) (MachineStatus, error)
	InspectEntities(ctx context.Context, p PlayerIndex, q InspectEntitiesQuery) (EntityDetails, error)
	Selected(ctx context.Context, p PlayerIndex) (Selection, error)
	ListTrains(ctx context.Context, p PlayerIndex, q TrainQuery) (TrainPage, error)
	ListTrainStops(ctx context.Context, p PlayerIndex, q StopQuery) (StopPage, error)
	ListMapTags(ctx context.Context, p PlayerIndex, q TagQuery) (TagPage, error)
	TraceCircuit(ctx context.Context, p PlayerIndex, q CircuitQuery) (CircuitTrace, error)
	ElectricNetworks(ctx context.Context, p PlayerIndex, area Area) (ElectricPage, error)
	Inventory(ctx context.Context, p PlayerIndex) (Inventory, error)
	// Version asks the game for its version, the bridge version and whether Space Age is active; Server is left empty.
	Version(ctx context.Context) (Version, error)
	DryRun(ctx context.Context, p PlayerIndex, bp Blueprint, origin Position) (DryRunReport, error)
	PutInCursor(ctx context.Context, p PlayerIndex, bp Blueprint) (entityCount int, err error)
	// PutStringInCursor puts a blueprint export string, byte-exact, into the player's cursor.
	PutStringInCursor(ctx context.Context, p PlayerIndex, s string) (entityCount int, err error)
	// PlaceBlueprint builds bp as ghosts with each entity at origin + position,
	// after rotating the design clockwise by dir (North, East, South or West).
	PlaceBlueprint(ctx context.Context, p PlayerIndex, bp Blueprint, origin Position, dir Direction) (Placement, error)
	// DryRunLibrary is DryRun for a blueprint of the game library, used by reference.
	DryRunLibrary(ctx context.Context, p PlayerIndex, ref LibraryRef, origin Position) (DryRunReport, error)
	// PutLibraryInCursor puts a library blueprint into the player's cursor.
	PutLibraryInCursor(ctx context.Context, p PlayerIndex, ref LibraryRef) (CursorResult, error)
	// PlaceLibraryBlueprint is PlaceBlueprint for a library blueprint; dir rotates it clockwise.
	PlaceLibraryBlueprint(ctx context.Context, p PlayerIndex, ref LibraryRef, origin Position, dir Direction) (Placement, error)
	// ClearPlacement removes the placement's ghosts that are not built yet.
	ClearPlacement(ctx context.Context, p PlayerIndex, id PlacementID) (removed int, err error)
	// MarkForDeconstruction orders the player's bots to remove these entities of
	// the player's force, like the deconstruction planner.
	MarkForDeconstruction(ctx context.Context, p PlayerIndex, targets []Target) (Deconstruction, error)
	// CancelDeconstruction undoes MarkForDeconstruction for entities not yet removed.
	CancelDeconstruction(ctx context.Context, p PlayerIndex, targets []Target) (Deconstruction, error)
	// PollChat returns up to limit player chat lines with id > sinceID (limit 0: default 200).
	PollChat(ctx context.Context, sinceID int64, limit int) (ChatPage, error)
	// Say prints text in chat under the bot's name: to one player, or to all when to is nil.
	Say(ctx context.Context, text string, to *PlayerIndex) error
	// ListLibrary lists the save's game blueprint library under q.Path.
	ListLibrary(ctx context.Context, q LibraryQuery) (LibraryListing, error)
	// InspectBlueprints summarises or pages through blueprints of the game library.
	InspectBlueprints(ctx context.Context, q InspectQuery) (InspectResult, error)
	// ExportBlueprint returns the exchange string of a library blueprint (ref)
	// or, when ref is nil, of the blueprint in the player's cursor.
	ExportBlueprint(ctx context.Context, p PlayerIndex, ref *LibraryRef) (BlueprintExport, error)
	// DryRunString is DryRunLibrary for a blueprint exchange string.
	DryRunString(ctx context.Context, p PlayerIndex, s string, origin Position) (DryRunReport, error)
	// PlaceString is PlaceLibraryBlueprint for a blueprint exchange string.
	PlaceString(ctx context.Context, p PlayerIndex, s string, origin Position, dir Direction) (Placement, error)
}

// BlueprintExport is an exported blueprint; Source is set for library blueprints.
type BlueprintExport struct {
	BlueprintString string         `json:"blueprint_string"`
	Source          *LibrarySource `json:"source,omitempty"`
}

// MaxInspectPaths caps the paths of one InspectBlueprints call; MaxInspectLimit caps its entity page.
const (
	MaxInspectPaths = 20
	MaxInspectLimit = 1000
)

// LibraryPath addresses a record of the game blueprint library by Factorio's own
// 1-based indices joined by "/" ("3", "3/2/7"). The library root is "".
type LibraryPath string

// LibraryRef names a library blueprint to use by reference. A non-empty
// ExpectedChecksum makes the call fail with record_changed if the record differs.
type LibraryRef struct {
	Path             LibraryPath
	ExpectedChecksum string
}

// LibrarySource says which library record a result came from.
type LibrarySource struct {
	Path     LibraryPath `json:"path"`
	Names    []string    `json:"names"`
	Checksum string      `json:"checksum"`
}

// CursorResult is a put_in_cursor result; Source is set for library blueprints.
type CursorResult struct {
	EntityCount int            `json:"entity_count"`
	Source      *LibrarySource `json:"source,omitempty"`
}

// LibraryQuery lists the subtree at Path. Depth 0 is unlimited, 1 lists direct
// children only. Known maps paths to checksums the caller already holds.
type LibraryQuery struct {
	Path  LibraryPath
	Depth int
	Known map[LibraryPath]string
}

// LibraryNode is one record of a listing. Type is blueprint, book, deconstruction
// or upgrade. Names (the labels along the path) is set only on the listing's root
// node. A node whose checksum matches Known, and whose whole subtree the listing
// would otherwise hold, is just {Path, Checksum, Unchanged}. Partial means the
// node's subtree is not shown in full (depth cut or truncation); such a node
// carries no Checksum, so it can never be short-circuited.
type LibraryNode struct {
	Path        LibraryPath   `json:"path"`
	Names       []string      `json:"names,omitempty"`
	Type        string        `json:"type,omitempty"`
	Label       string        `json:"label,omitempty"`
	Description string        `json:"description,omitempty"` // at most 200 chars, "…" appended when cut
	Preview     bool          `json:"preview,omitempty"`
	Checksum    string        `json:"checksum,omitempty"`
	Entities    int           `json:"entities,omitempty"`
	ChildCount  int           `json:"child_count,omitempty"`
	Children    []LibraryNode `json:"children,omitempty"`
	Unchanged   bool          `json:"unchanged,omitempty"`
	Partial     bool          `json:"partial,omitempty"`
}

// LibraryListing is a ListLibrary result; Truncated means the node limit (500) cut it short.
type LibraryListing struct {
	Root      LibraryNode `json:"root"`
	Truncated bool        `json:"truncated,omitempty"`
}

// InspectDetail is "summary" (default) or "full".
type InspectDetail string

// InspectQuery names blueprints (a book path expands to its blueprints). Limit
// and Offset page the entities of "full" results.
type InspectQuery struct {
	Paths  []LibraryPath
	Detail InspectDetail
	Limit  int
	Offset int
	Known  map[LibraryPath]string
}

// BlueprintSummary is the compact digest of one blueprint.
type BlueprintSummary struct {
	EntityCounts     map[string]int `json:"entity_counts"`
	Recipes          map[string]int `json:"recipes,omitempty"`
	Footprint        Area           `json:"footprint"`
	Cost             []ItemStack    `json:"cost,omitempty"`
	Tiles            map[string]int `json:"tiles,omitempty"`
	SnapToGrid       *Position      `json:"snap_to_grid,omitempty"`
	AbsoluteSnapping bool           `json:"absolute_snapping,omitempty"`
	Wires            bool           `json:"wires,omitempty"`
}

// ItemError is a per-item failure inside an otherwise successful call.
type ItemError struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

// InspectResult is an InspectBlueprints result. Truncated means books expanded
// to more than MaxInspectPaths blueprints and only the first ones are listed.
type InspectResult struct {
	Results   []BlueprintInspection `json:"results"`
	Truncated bool                  `json:"truncated,omitempty"`
}

// BlueprintInspection is one blueprint's result. Entities holds the page of
// get_blueprint_entities() verbatim (full detail only) out of Total.
type BlueprintInspection struct {
	Path        LibraryPath       `json:"path"`
	Names       []string          `json:"names,omitempty"`
	Checksum    string            `json:"checksum,omitempty"`
	Unchanged   bool              `json:"unchanged,omitempty"`
	Error       *ItemError        `json:"error,omitempty"`
	Description string            `json:"description,omitempty"`
	Summary     *BlueprintSummary `json:"summary,omitempty"`
	Entities    json.RawMessage   `json:"entities,omitempty"`
	Total       int               `json:"total,omitempty"`
}

// Target names one entity on the player's surface, as find_entities reports it.
type Target struct {
	Name     string   `json:"name" jsonschema:"entity name from find_entities"`
	Position Position `json:"position" jsonschema:"entity position from find_entities"`
}

// MaxTargets caps one deconstruction call.
const MaxTargets = 1000

type SkippedTarget struct {
	Index  int    `json:"index"`
	Reason string `json:"reason" jsonschema:"not_found, other_force, already_marked, not_minable or not_marked"`
}

// Deconstruction reports a mark or cancel call: Count is marked or cancelled.
type Deconstruction struct {
	Count   int             `json:"count"`
	Skipped []SkippedTarget `json:"skipped"`
}

// ChatMessage is one line a player typed in game chat.
type ChatMessage struct {
	ID          int64       `json:"id"`
	Tick        uint64      `json:"tick"`
	PlayerIndex PlayerIndex `json:"player_index"`
	PlayerName  string      `json:"player_name"`
	Admin       bool        `json:"admin"`
	Message     string      `json:"message"`
}

// ChatPage is a poll_chat result; LastID is the newest id the mod has issued.
type ChatPage struct {
	LastID   int64         `json:"last_id"`
	Messages []ChatMessage `json:"messages"`
	// PlayersOnline names the connected players; empty from mods before it was added.
	PlayersOnline []string `json:"players_online"`
}

// PlacementID names one place_blueprint call, for clear_placement.
type PlacementID int

// SkippedEntity is an entity of a placement that was not placed. Designs skip
// by Index; library placements skip by Name with the Count that was not placed.
type SkippedEntity struct {
	Index *int   `json:"index,omitempty"`
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

// Placement reports a place_blueprint call. Skipped entities collided with
// something on the map; trees and rocks in the way are marked for deconstruction.
type Placement struct {
	PlacementID PlacementID `json:"placement_id"`
	GhostCount  int         `json:"ghost_count"` // entity ghosts
	// TileGhostCount counts tile ghosts (library blueprints with tiles); clear_placement removes them too.
	TileGhostCount int             `json:"tile_ghost_count,omitempty"`
	Skipped        []SkippedEntity `json:"skipped"`
	Source         *LibrarySource  `json:"source,omitempty"`
}

// ErrorCode is a stable contract error code.
type ErrorCode string

const (
	CodeBadRequest       ErrorCode = "bad_request"
	CodePlayerNotFound   ErrorCode = "player_not_found"
	CodeNoCharacter      ErrorCode = "no_character"
	CodeAreaTooLarge     ErrorCode = "area_too_large"
	CodeCursorBusy       ErrorCode = "cursor_busy"
	CodeInvalidBlueprint ErrorCode = "invalid_blueprint"
	CodeInternal         ErrorCode = "internal"
	CodeNotAllowed       ErrorCode = "not_allowed"
	CodeUnknownPlacement ErrorCode = "unknown_placement"
	CodeRecordNotFound   ErrorCode = "record_not_found"
	CodeRecordPreview    ErrorCode = "record_preview"
	CodeRecordChanged    ErrorCode = "record_changed"
	CodeNotFound         ErrorCode = "not_found"
	CodeNotVisible       ErrorCode = "not_visible"
	CodeCursorEmpty      ErrorCode = "cursor_empty"
	CodeTooLarge         ErrorCode = "too_large"
)

// GameError is a contract error raised by the mod. errors.Is matches on Code,
// so errors.Is(err, domain.ErrCursorBusy) works.
type GameError struct {
	Code    ErrorCode
	Message string
}

func (e *GameError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

func (e *GameError) Is(target error) bool {
	t, ok := target.(*GameError)
	return ok && t.Code == e.Code
}

var (
	ErrBadRequest       = &GameError{Code: CodeBadRequest}
	ErrPlayerNotFound   = &GameError{Code: CodePlayerNotFound}
	ErrNoCharacter      = &GameError{Code: CodeNoCharacter}
	ErrAreaTooLarge     = &GameError{Code: CodeAreaTooLarge}
	ErrCursorBusy       = &GameError{Code: CodeCursorBusy}
	ErrInvalidBlueprint = &GameError{Code: CodeInvalidBlueprint}
	ErrInternal         = &GameError{Code: CodeInternal}
	ErrNotAllowed       = &GameError{Code: CodeNotAllowed}
	ErrUnknownPlacement = &GameError{Code: CodeUnknownPlacement}
	ErrRecordNotFound   = &GameError{Code: CodeRecordNotFound}
	ErrRecordPreview    = &GameError{Code: CodeRecordPreview}
	ErrRecordChanged    = &GameError{Code: CodeRecordChanged}
	ErrCursorEmpty      = &GameError{Code: CodeCursorEmpty}
	ErrTooLarge         = &GameError{Code: CodeTooLarge}
)
