//go:build integration

// Package integration runs the mod in headless Factorio (podman) and checks
// the RCON contract plus the game-API behaviour the mod relies on (see
// docs/notes.md). A headless server has no players, so player-bound functions
// are covered by the contract fixtures and the live dev server, not here.
//
//	scripts/integration.sh          # FMCP_KEEP=1 leaves the container running
package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"bentonroberts.com/factorio/mcp/internal/adapter/rcon"
	"bentonroberts.com/factorio/mcp/internal/domain"
	"bentonroberts.com/factorio/mcp/internal/release"
	"bentonroberts.com/factorio/mcp/internal/softmod"
)

const (
	image    = "docker.io/factoriotools/factorio:stable-2.1.25"
	password = "itest"
)

// The mod and soft-mod modes have their own container, port and volume, so
// they can run at the same time.
var (
	container = "fmcp-itest"
	rconAddr  = "127.0.0.1:27215"
	volume    = "itest"
)

func init() {
	if os.Getenv("FMCP_SOFTMOD") != "" {
		container, rconAddr, volume = "fmcp-itest-soft", "127.0.0.1:27216", "itest-soft"
	}
}

var conn *rcon.Conn

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(file))
}

func TestMain(m *testing.M) {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "integration setup:", err)
		stop()
		os.Exit(1)
	}
	code := m.Run()
	if os.Getenv("FMCP_KEEP") == "" {
		stop()
	}
	os.Exit(code)
}

func podman(args ...string) (string, error) {
	out, err := exec.Command("podman", args...).CombinedOutput()
	return string(out), err
}

func stop() {
	conn.Close()
	podman("rm", "-f", container)
}

// start prepares a /factorio volume under .dev (podman machine shares /Users),
// runs the server with a fresh base-game map, and waits for the mod over RCON.
func start() error {
	vol := filepath.Join(repoRoot(), ".dev", volume)
	os.RemoveAll(vol)
	for _, d := range []string{"config", "mods", "saves"} {
		if err := os.MkdirAll(filepath.Join(vol, d), 0o755); err != nil {
			return err
		}
	}
	settings, err := serverSettings()
	if err != nil {
		return err
	}
	files := map[string]string{"config/rconpw": password, "config/server-settings.json": settings}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(vol, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	podman("rm", "-f", container)
	runArgs := []string{"run", "-d", "--name", container, "-p", rconAddr + ":27015/tcp",
		"-v", vol + ":/factorio", "-e", "SAVE_NAME=itest"}
	libSave := os.Getenv("FMCP_LIBRARY_SAVE")
	soft := os.Getenv("FMCP_SOFTMOD") != ""
	if !soft {
		// The zip players download, not the source folder.
		name, zip, err := release.ModZip(repoRoot())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(vol, "mods", name), zip, 0o644); err != nil {
			return err
		}
	}
	switch {
	case libSave != "":
		// A user save is only ever read; the container gets a rewritten copy.
		if err := librarySave(vol, libSave, soft); err != nil {
			return err
		}
		runArgs = append(runArgs, "-e", "LOAD_LATEST_SAVE=false", "-e", "DLC_SPACE_AGE=true", image)
	case soft:
		// Soft-mod mode: empty mods dir; the library rides in the save.
		if err := softmodSave(vol); err != nil {
			return err
		}
		runArgs = append(runArgs, "-e", "LOAD_LATEST_SAVE=false", "-e", "DLC_SPACE_AGE=false", image)
	default:
		runArgs = append(runArgs, "-e", "GENERATE_NEW_SAVE=true", "-e", "DLC_SPACE_AGE=false", image)
	}
	if out, err := podman(runArgs...); err != nil {
		return fmt.Errorf("podman run: %v: %s", err, out)
	}

	conn = rcon.Dial(rconAddr, password)
	deadline := time.Now().Add(5 * time.Minute)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, err := rcon.NewGame(conn).PollChat(ctx, 0, 1)
		cancel()
		if err == nil {
			return nil
		}
		// The save is new, so the first command only triggers the game's
		// achievements warning; the adapter must get past it by itself.
		if errors.Is(err, rcon.ErrBadReply) {
			return fmt.Errorf("first call on a fresh save: %w", err)
		}
		if state, _ := podman("inspect", "-f", "{{.State.Running}}", container); strings.TrimSpace(state) != "true" {
			logs, _ := podman("logs", "--tail", "15", container)
			return fmt.Errorf("container stopped: %v\n%s", err, logs)
		}
		if time.Now().After(deadline) {
			logs, _ := podman("logs", "--tail", "40", container)
			return fmt.Errorf("server not ready: %v\n%s", err, logs)
		}
		time.Sleep(3 * time.Second)
	}
}

// librarySave copies the user's save into the volume, with the soft-mod
// injected (soft mode) or stripped (mod mode, where mods/ supplies the library).
func librarySave(vol, src string, soft bool) error {
	in, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	var out []byte
	if soft {
		out, err = softmod.Inject(in)
	} else {
		out, err = softmod.Remove(in)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(vol, "saves", "itest.zip"), out, 0o644)
}

// softmodSave creates a fresh freeplay save and injects the library into it.
func softmodSave(vol string) error {
	save := filepath.Join(vol, "saves", "itest.zip")
	if out, err := podman("run", "--rm", "-v", vol+":/factorio", "--entrypoint", "/opt/factorio/bin/x64/factorio",
		image, "--create", "/factorio/saves/itest.zip"); err != nil {
		return fmt.Errorf("create save: %v: %s", err, out)
	}
	in, err := os.ReadFile(save)
	if err != nil {
		return err
	}
	out, err := softmod.Inject(in)
	if err != nil {
		return err
	}
	return os.WriteFile(save, out, 0o644)
}

// serverSettings takes the image's example settings (the server rejects files
// missing any key) and overrides what an unattended test server needs.
func serverSettings() (string, error) {
	out, err := exec.Command("podman", "run", "--rm", "--entrypoint", "cat", image,
		"/opt/factorio/data/server-settings.example.json").Output()
	if err != nil {
		return "", fmt.Errorf("read example settings: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		return "", err
	}
	m["name"] = "fmcp-itest"
	m["visibility"] = map[string]any{"public": false, "lan": false}
	m["require_user_verification"] = false
	m["auto_pause"] = false // no players will join, so the game must run unpaused
	m["autosave_interval"] = 0
	b, err := json.Marshal(m)
	return string(b), err
}

// lua runs a console command whose body ends by printing JSON and decodes it into out.
func lua(t *testing.T, body string, out any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := "/sc " + strings.ReplaceAll(strings.TrimSpace(body), "\n", " ")
	reply, err := conn.Execute(ctx, cmd)
	if err == nil && strings.Contains(reply, "Please repeat the command") {
		reply, err = conn.Execute(ctx, cmd)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(reply)), out); err != nil {
		t.Fatalf("reply %q: %v", reply, err)
	}
}

// freshMapOnly skips tests that assume a new map (empty chat log, everything researched
// is not required but assembling-machine-2 must be buildable) when a user save is loaded.
func freshMapOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("FMCP_LIBRARY_SAVE") != "" {
		t.Skip("assumes a freshly generated map; FMCP_LIBRARY_SAVE loads a user save")
	}
}

// --- contract through the real mod --------------------------------------------

func TestContractWithoutPlayers(t *testing.T) {
	freshMapOnly(t)
	ctx := context.Background()
	g := rcon.NewGame(conn)
	page, err := g.PollChat(ctx, 0, 0)
	if err != nil || page.LastID != 0 || len(page.Messages) != 0 {
		t.Fatalf("poll_chat: %+v %v", page, err)
	}
	if err := g.Say(ctx, "integration test", nil); err != nil {
		t.Fatalf("say broadcast: %v", err)
	}
	one := domain.PlayerIndex(1)
	if err := g.Say(ctx, "hi", &one); !errors.Is(err, domain.ErrPlayerNotFound) {
		t.Fatalf("say to missing player: %v", err)
	}
	if _, err := g.Summary(ctx, 1, domain.SummaryQuery{}); !errors.Is(err, domain.ErrPlayerNotFound) {
		t.Fatalf("get_summary: %v", err)
	}
	if _, err := g.FindEntities(ctx, 1, domain.EntityQuery{}); !errors.Is(err, domain.ErrPlayerNotFound) {
		t.Fatalf("find_entities: %v", err)
	}
	if st, err := g.Stats(ctx); err != nil || st.Tick <= 0 || len(st.Surfaces) == 0 {
		t.Fatalf("get_stats: %+v %v", st, err)
	}
}

// --- game-API assumptions -------------------------------------------------------

// prepare clears a lab-tiled square around the origin of nauvis once.
func prepare(t *testing.T) {
	t.Helper()
	var ok bool
	lua(t, `
local s = game.surfaces.nauvis
s.request_to_generate_chunks({0, 0}, 3)
s.force_generate_chunk_requests()
for _, e in pairs(s.find_entities_filtered{area = {{-64, -64}, {64, 64}}}) do
  if e.valid and e.type ~= "character" then e.destroy() end
end
local tiles = {}
for x = -64, 63 do for y = -64, 63 do tiles[#tiles + 1] = {name = "lab-dark-1", position = {x, y}} end end
s.set_tiles(tiles)
rcon.print("true")`, &ok)
}

type ghost struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	D    int     `json:"d"`
}

func sorted(gs []ghost) string {
	var s []string
	for _, g := range gs {
		s = append(s, fmt.Sprintf("%s@%g,%g/d%d", g.Name, g.X, g.Y, g.D))
	}
	sort.Strings(s)
	return strings.Join(s, " ")
}

// build mirrors placement.lua: absolute 1x1 snapping, forced mode, built at floor(origin).
const buildFn = `
local s, f = game.surfaces.nauvis, game.forces.player
local function build(ents, pos)
  local inv = game.create_inventory(1)
  local st = inv[1]
  st.set_stack{name = "blueprint"}
  st.set_blueprint_entities(ents)
  st.blueprint_snap_to_grid = {1, 1}
  st.blueprint_absolute_snapping = true
  local gs = st.build_blueprint{surface = s, force = f, position = pos, build_mode = defines.build_mode.forced}
  inv.destroy()
  local out = {}
  for _, g in pairs(gs) do out[#out + 1] = {name = g.ghost_name, x = g.position.x, y = g.position.y, d = g.direction} end
  for _, g in pairs(gs) do g.destroy() end
  return out
end
`

func TestBuildBlueprintAnchorsAtFloorPlusPosition(t *testing.T) {
	freshMapOnly(t)
	prepare(t)
	var res struct {
		Plain, Negative, Blocked []ghost
	}
	lua(t, buildFn+`
local plain = build({
  {entity_number = 1, name = "assembling-machine-2", position = {1.5, 1.5}},
  {entity_number = 2, name = "transport-belt", position = {3.5, 0.5}, direction = 8}}, {x = 10, y = 10})
local negative = build({
  {entity_number = 1, name = "assembling-machine-2", position = {-1.5, 1.5}, direction = 4},
  {entity_number = 2, name = "transport-belt", position = {-0.5, 3.5}, direction = 12}}, {x = 20, y = 10})
local rock = s.create_entity{name = "stone-furnace", position = {31, 11}, force = f}
local blocked = build({
  {entity_number = 1, name = "transport-belt", position = {0.5, 0.5}},
  {entity_number = 2, name = "transport-belt", position = {4.5, 0.5}}}, {x = 30, y = 10})
rock.destroy()
rcon.print(helpers.table_to_json{plain = plain, negative = negative, blocked = blocked})`, &res)

	if got, want := sorted(res.Plain), "assembling-machine-2@11.5,11.5/d0 transport-belt@13.5,10.5/d8"; got != want {
		t.Errorf("plain: got %s want %s", got, want)
	}
	if got, want := sorted(res.Negative), "assembling-machine-2@18.5,11.5/d4 transport-belt@19.5,13.5/d12"; got != want {
		t.Errorf("negative positions (rotated design): got %s want %s", got, want)
	}
	if got, want := sorted(res.Blocked), "transport-belt@34.5,10.5/d0"; got != want {
		t.Errorf("forced mode must skip only the colliding entity: got %s want %s", got, want)
	}
}

func TestFindEntityAndDeconstruction(t *testing.T) {
	prepare(t)
	var res struct {
		Found, ByUnitNil, Ordered, Marked, AfterCancel bool
	}
	lua(t, `
local s, f = game.surfaces.nauvis, game.forces.player
local e = s.create_entity{name = "assembling-machine-1", position = {40.5, 40.5}, force = f}
local g = s.find_entity("assembling-machine-1", {40.5, 40.5})
local r = {found = g == e, byUnitNil = game.get_entity_by_unit_number(e.unit_number) == nil}
r.ordered = g.order_deconstruction(f)
r.marked = g.to_be_deconstructed()
g.cancel_deconstruction(f)
r.afterCancel = g.to_be_deconstructed()
e.destroy()
rcon.print(helpers.table_to_json(r))`, &res)
	if !res.Found || !res.Ordered || !res.Marked || res.AfterCancel {
		t.Fatalf("deconstruction: %+v", res)
	}
	if !res.ByUnitNil {
		t.Log("get_entity_by_unit_number now finds assemblers; find_entity is still correct")
	}
}

func TestChartingAndItemFlowUnits(t *testing.T) {
	var started bool
	lua(t, `
local f = game.forces.player
f.chart(game.surfaces.nauvis, {{0, 0}, {31, 31}})
f.get_item_production_statistics(game.surfaces.nauvis).on_flow("iron-plate", 600)
rcon.print("true")`, &started)

	var res struct {
		Charted, Far bool
		Flow         float64
		Empty        string
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		time.Sleep(2 * time.Second)
		lua(t, `
local f, s = game.forces.player, game.surfaces.nauvis
local st = f.get_item_production_statistics(s)
rcon.print(helpers.table_to_json{
  charted = f.is_chunk_charted(s, {x = 0, y = 0}),
  far = f.is_chunk_charted(s, {x = 30000, y = 30000}),
  flow = st.get_flow_count{name = "iron-plate", category = "input",
    precision_index = defines.flow_precision_index.one_minute, count = false},
  empty = helpers.table_to_json({}),
})`, &res)
		if res.Charted || time.Now().After(deadline) {
			break
		}
	}
	if res.Far {
		t.Errorf("a far, never charted chunk reports charted")
	}
	if res.Flow != 600 {
		t.Errorf("one-minute item flow without sample_index should be the per-minute total 600, got %v", res.Flow)
	}
	if res.Empty != "{}" {
		t.Errorf(`table_to_json({}) = %q, want "{}"`, res.Empty)
	}
	if !res.Charted {
		// Observed on the 2.1.25 headless image: force.chart and chart_all never
		// mark chunks charted with no player connected. The live dev server, with
		// players, charts normally; see docs/notes.md.
		t.Log("headless server does not chart without players; charted=true path not testable here")
	}
}

func decodeEnts(t *testing.T, raw json.RawMessage) []libEnt {
	t.Helper()
	var ents []libEnt
	if err := json.Unmarshal(raw, &ents); err != nil {
		t.Fatalf("entities: %v", err)
	}
	return ents
}

// --- game blueprint library (opt-in: FMCP_LIBRARY_SAVE=<save with a Game blueprints library>) ---

type libEnt struct {
	EntityNumber int             `json:"entity_number"`
	Name         string          `json:"name"`
	Position     domain.Position `json:"position"`
	Direction    int             `json:"direction"`
	Recipe       string          `json:"recipe"`
	Wires        json.RawMessage `json:"wires"`
}

// walk collects the listing's nodes of one type, depth first.
func walk(n domain.LibraryNode, typ string, out *[]domain.LibraryNode) {
	if n.Type == typ {
		*out = append(*out, n)
	}
	for _, c := range n.Children {
		walk(c, typ, out)
	}
}

// TestGameLibraryRoundTrip lists, inspects and replays the build of a user save's library.
// Placement itself needs a player (none on a headless server), so record_changed and the
// player-bound paths are covered by the Lua contract stubs, not here.
func TestGameLibraryRoundTrip(t *testing.T) {
	if os.Getenv("FMCP_LIBRARY_SAVE") == "" {
		t.Skip("set FMCP_LIBRARY_SAVE=<path to a save with a Game blueprints library> to run")
	}
	ctx := context.Background()
	g := rcon.NewGame(conn)

	start := time.Now()
	list, err := g.ListLibrary(ctx, domain.LibraryQuery{})
	cold := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	for i := 0; i < 5; i++ {
		if _, err := g.ListLibrary(ctx, domain.LibraryQuery{}); err != nil {
			t.Fatal(err)
		}
	}
	warm := time.Since(start) / 5
	var bps, books []domain.LibraryNode
	walk(list.Root, "blueprint", &bps)
	walk(list.Root, "book", &books)
	var decons, ups []domain.LibraryNode
	walk(list.Root, "deconstruction", &decons)
	walk(list.Root, "upgrade", &ups)
	t.Logf("library: %d top-level, %d blueprints, %d books, %d deconstruction, %d upgrade; list %v first, %v avg of 5 (RCON included)",
		len(list.Root.Children), len(bps), len(books), len(decons), len(ups), cold, warm)
	for _, n := range append(append([]domain.LibraryNode{}, bps...), books...) {
		if n.Path == "" || n.Checksum == "" || (n.Type == "") {
			t.Errorf("node missing path/checksum: %+v", n)
		}
	}
	if len(bps) == 0 {
		t.Fatal("save has no blueprints in the Game library")
	}
	// Checksum cost: listing a single record is one export_record + byte loop + RCON.
	for _, n := range bps {
		start := time.Now()
		for i := 0; i < 5; i++ {
			if _, err := g.ListLibrary(ctx, domain.LibraryQuery{Path: n.Path}); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("list of %s (%d entities): %v avg", n.Path, n.Entities, time.Since(start)/5)
	}

	// A known root checksum short-circuits the whole listing.
	again, err := g.ListLibrary(ctx, domain.LibraryQuery{Known: map[domain.LibraryPath]string{"": list.Root.Checksum}})
	if err != nil || !again.Root.Unchanged {
		t.Errorf("known root checksum should be unchanged: %+v %v", again.Root, err)
	}
	if list.Root.Checksum == "" {
		t.Errorf("root has no checksum")
	}

	// Discover targets by full inspection.
	var recipePath, wirePath domain.LibraryPath
	var recipeEnts []libEnt
	for _, n := range bps {
		res, err := inspectResults(ctx, g, domain.InspectQuery{Paths: []domain.LibraryPath{n.Path}, Detail: "full", Limit: domain.MaxInspectLimit})
		if err != nil || len(res) != 1 || res[0].Error != nil {
			t.Fatalf("inspect %s: %+v %v", n.Path, res, err)
		}
		if res[0].Checksum != n.Checksum {
			t.Errorf("%s: inspect checksum %s != list checksum %s", n.Path, res[0].Checksum, n.Checksum)
		}
		ents := decodeEnts(t, res[0].Entities)
		for len(ents) < res[0].Total { // page through the rest
			more, err := inspectResults(ctx, g, domain.InspectQuery{Paths: []domain.LibraryPath{n.Path}, Detail: "full", Limit: domain.MaxInspectLimit, Offset: len(ents)})
			if err != nil || len(more) != 1 || more[0].Error != nil {
				t.Fatalf("inspect %s at %d: %+v %v", n.Path, len(ents), more, err)
			}
			page := decodeEnts(t, more[0].Entities)
			if len(page) == 0 {
				t.Fatalf("%s: empty page at offset %d of %d", n.Path, len(ents), res[0].Total)
			}
			ents = append(ents, page...)
		}
		if len(ents) != res[0].Total {
			t.Errorf("%s: total %d but %d entities", n.Path, res[0].Total, len(ents))
		}
		for _, e := range ents {
			if e.Recipe != "" && recipePath == "" {
				recipePath, recipeEnts = n.Path, ents
				if res[0].Summary == nil || len(res[0].Summary.Recipes) == 0 {
					t.Errorf("%s: entity has a recipe but summary.recipes is empty", n.Path)
				}
			}
			if len(e.Wires) > 0 && wirePath == "" {
				wirePath = n.Path
				if res[0].Summary == nil || !res[0].Summary.Wires {
					t.Errorf("%s: entity has wires but summary.wires is false", n.Path)
				}
			}
		}
		// a second call with the checksum answers unchanged
		un, err := inspectResults(ctx, g, domain.InspectQuery{Paths: []domain.LibraryPath{n.Path}, Known: map[domain.LibraryPath]string{n.Path: n.Checksum}})
		if err != nil || len(un) != 1 || !un[0].Unchanged {
			t.Errorf("%s: known checksum should be unchanged: %+v %v", n.Path, un, err)
		}
	}
	if recipePath == "" {
		t.Error("no blueprint with a recipe entity in the library")
	}
	if wirePath == "" {
		t.Log("no blueprint with wires in this library; wire assertions skipped")
	}

	if len(books) == 0 {
		t.Log("no book in this library; book assertions skipped")
	}
	for _, b := range books {
		res, err := inspectResults(ctx, g, domain.InspectQuery{Paths: []domain.LibraryPath{b.Path}})
		if err != nil {
			t.Fatalf("inspect book %s: %v", b.Path, err)
		}
		var inside []domain.LibraryNode
		walk(b, "blueprint", &inside)
		if want := min(len(inside), domain.MaxInspectPaths); len(res) != want {
			t.Errorf("book %s: inspection expanded to %d blueprints, want %d of %d", b.Path, len(res), want, len(inside))
		}
	}

	// Placement needs a connected player (none on a headless server), so run the same
	// copy-and-build sequence placement.lua uses, against the live record.
	if recipePath != "" {
		checkBuild(t, recipePath, recipeEnts)
	}
}

// inspectResults returns the per-blueprint results of an inspection.
func inspectResults(ctx context.Context, g domain.GamePort, q domain.InspectQuery) ([]domain.BlueprintInspection, error) {
	r, err := g.InspectBlueprints(ctx, q)
	return r.Results, err
}

// ghostList decodes Lua's table_to_json, which renders an empty list as {}.
type ghostList []ghost

func (l *ghostList) UnmarshalJSON(b []byte) error {
	if strings.TrimSpace(string(b)) == "{}" {
		*l = nil
		return nil
	}
	return json.Unmarshal(b, (*[]ghost)(l))
}

type buildResult struct {
	RC     int
	Ghosts ghostList
	Recipe map[string]string
}

// libBuild replays placement.lua's place_library on a cleared, lab-tiled patch far
// from the base: library.copy_into (import_stack of export_record), forced absolute 1x1
// snapping, build_blueprint at floor(origin) + shift (the TURN_SHIFT entry for dir).
func libBuild(t *testing.T, path domain.LibraryPath, dir, ox, oy, half int, shift [2]int) buildResult {
	t.Helper()
	var out buildResult
	lua(t, fmt.Sprintf(`
local OX, OY, H = %d, %d, %d
local CX, CY = 4000, 4000
local idx = {%s}
local rec = game.blueprints[idx[1]]
for i = 2, #idx do rec = rec.contents[idx[i]] end
local s, f = game.surfaces.nauvis, game.forces.player
s.request_to_generate_chunks({x = 4000, y = 4000}, 4)
s.force_generate_chunk_requests()
local tiles = {}
for x = CX-H, CX+H-1 do for y = CY-H, CY+H-1 do tiles[#tiles + 1] = {name = "lab-dark-1", position = {x, y}} end end
s.set_tiles(tiles)
for _, e in pairs(s.find_entities_filtered{area = {{CX-H, CY-H}, {CX+H, CY+H}}}) do e.destroy() end
local inv = game.create_inventory(2)
local st = inv[1]
local rc = st.import_stack(rec.export_record())
st.blueprint_snap_to_grid = {1, 1}
st.blueprint_absolute_snapping = true
local gs = st.build_blueprint{surface = s, force = f, position = {x = OX + (%d), y = OY + (%d)}, direction = %d,
  build_mode = defines.build_mode.forced}
local out = {}
for _, g in pairs(gs) do out[#out + 1] = {name = g.ghost_name, x = g.position.x, y = g.position.y, d = g.direction} end
local chk = inv[2]
chk.set_stack{name = "blueprint"}
chk.create_blueprint{surface = s, force = f, area = {{CX-H, CY-H}, {CX+H, CY+H}}}
local recipes = {}
for _, e in pairs(chk.get_blueprint_entities() or {}) do
  if e.recipe then recipes[e.name .. "@" .. e.position.x .. "," .. e.position.y] = e.recipe end
end
for _, g in pairs(gs) do g.destroy() end
inv.destroy()
rcon.print(helpers.table_to_json{rc = rc, ghosts = out, recipe = recipes})`, ox, oy, half, strings.ReplaceAll(string(path), "/", ","), shift[0], shift[1], dir), &out)
	return out
}

// turnShift reads placement.lua's TURN_SHIFT, the one place the shift is defined.
func turnShift(t *testing.T) map[int][2]int {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(repoRoot(), "mod", "factorio_mcp", "fmcp", "placement.lua"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`M\.TURN_SHIFT = \{(.*)\}`).FindSubmatch(src)
	if line == nil {
		t.Fatal("TURN_SHIFT not found in placement.lua")
	}
	out := map[int][2]int{}
	for _, m := range regexp.MustCompile(`\[(\d+)\] = \{ (-?\d+), (-?\d+) \}`).FindAllStringSubmatch(string(line[1]), -1) {
		var d, x, y int
		fmt.Sscan(m[1], &d)
		fmt.Sscan(m[2], &x)
		fmt.Sscan(m[3], &y)
		out[d] = [2]int{x, y}
	}
	if len(out) != 4 {
		t.Fatalf("TURN_SHIFT parsed as %v", out)
	}
	return out
}

// turn rotates (x, y) clockwise about the design origin by k quarter turns, as designs do.
func turn(x, y float64, k int) (float64, float64) {
	for ; k > 0; k-- {
		x, y = -y, x
	}
	return x, y
}

func checkBuild(t *testing.T, path domain.LibraryPath, ents []libEnt) {
	t.Helper()
	shifts := turnShift(t)
	minX, maxX, minY, maxY := ents[0].Position.X, ents[0].Position.X, ents[0].Position.Y, ents[0].Position.Y
	for _, e := range ents {
		minX, maxX = math.Min(minX, e.Position.X), math.Max(maxX, e.Position.X)
		minY, maxY = math.Min(minY, e.Position.Y), math.Max(maxY, e.Position.Y)
	}
	half := int(math.Max(maxX-minX, maxY-minY)) + 40
	// For each direction, pick the origin that centres the turned design on (4000, 4000).
	for k, dir := range []int{0, 4, 8, 12} {
		cx, cy := turn((minX+maxX)/2, (minY+maxY)/2, k)
		ox, oy := 4000-int(math.Floor(cx)), 4000-int(math.Floor(cy))
		r := libBuild(t, path, dir, ox, oy, half, shifts[dir])
		if r.RC != 0 {
			t.Fatalf("import_stack returned %d", r.RC)
		}
		// Design semantics: ghost = floor(origin) + the position turned about the origin.
		var want []ghost
		for _, e := range ents {
			x, y := turn(e.Position.X, e.Position.Y, k)
			want = append(want, ghost{Name: e.Name, X: float64(ox) + x, Y: float64(oy) + y})
		}
		got := make([]ghost, len(r.Ghosts))
		for i, g := range r.Ghosts {
			g.D = 0 // direction-less entities (poles) keep 0, so compare positions only
			got[i] = g
		}
		if g, w := sorted(got), sorted(want); g != w {
			t.Errorf("direction %d ghosts:\n got %s\nwant %s", dir, g, w)
		}
		if dir == 0 { // recipes survive onto the ghosts (read back by blueprinting them)
			bad, nrec := 0, 0
			for _, e := range ents {
				if e.Recipe == "" {
					continue
				}
				nrec++
				if r.Recipe[fmt.Sprintf("%s@%g,%g", e.Name, float64(ox)+e.Position.X, float64(oy)+e.Position.Y)] != e.Recipe {
					bad++
				}
			}
			if bad > 0 {
				t.Errorf("%d of %d recipe entities lost their recipe on the ghost (read back: %v)", bad, nrec, r.Recipe)
			}
		}
	}

	// The model the shift derives from: unshifted, the game turns about the centre of the
	// build tile, so East puts (x, y) at (1-y, x) instead of the design's (-y, x).
	cx, cy := turn((minX+maxX)/2, (minY+maxY)/2, 1)
	ox, oy := 4000-int(math.Floor(cx)), 4000-int(math.Floor(cy))
	r := libBuild(t, path, 4, ox, oy, half, [2]int{0, 0})
	var raw []ghost
	for _, e := range ents {
		x, y := turn(e.Position.X, e.Position.Y, 1)
		raw = append(raw, ghost{Name: e.Name, X: float64(ox) + x + 1, Y: float64(oy) + y})
	}
	got := make([]ghost, len(r.Ghosts))
	for i, g := range r.Ghosts {
		g.D = 0
		got[i] = g
	}
	if g, w := sorted(got), sorted(raw); g != w {
		t.Errorf("raw East turn should land one tile east of the design turn:\n got %s\nwant %s", g, w)
	}
}
