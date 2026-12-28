# Implementation notes

Findings from the live 2.1.25 dev server that the specs don't state.

- **Factorio 2.1.** The mod declares `factorio_version: "2.1"`; 2.1 refuses mods marked 2.0.
- **Item flow units.** `LuaFlowStatistics.get_flow_count{precision_index = one_minute, count = false}`
  without `sample_index` returns the total over the last minute, i.e. a per-minute rate
  (injected 600 plates → 600). `summary.ITEM_PER_MIN = 1`.
- **Electric flow units: joules per tick.** On a Fulgora turbine network the mean of
  `energy_generated_last_tick * 60` over 5 s divided by the `five_seconds` flow was 60.2, so
  `kW = flow * 60 / 1000` (`summary.ELECTRIC_KW`). Vulcanus solar (4394 panels, 927 MW vs
  ~1054 MW peak) agrees. Scripted electric-energy-interfaces don't show up in the statistics.
- **RCON size.** Factorio 2.1 accepted a 200 KB command and returned a 500 KB `rcon.print` in a
  single packet. gorcon caps commands at 1000 characters and replies at 4 KiB, so the adapter
  uses its own Source RCON client (`internal/adapter/rcon/conn.go`).
- **Empty tables.** `helpers.table_to_json({})` emits `{}`. The Go adapter rewrites every empty
  `{}`/`[]` to null before decoding and returns empty, non-nil lists.
- **Achievement prompt.** The first `/sc` in a save is not run. The game shows the command and
  "Please repeat the command to proceed" in chat and sends an empty RCON reply; the adapter
  repeats the command once.
- **Lua tests** run in Go via gopher-lua (Lua 5.1) instead of busted, so `go test ./...` covers
  both sides. Keep mod code 5.1-compatible (no `goto`, no integer division `//`).
- `SAVE=current scripts/devserver.sh` serves a copy of a save placed at `.dev/saves/current.zip`.
- The dev server keeps running after "Got EOF on stdin"; stdin is not needed.

## v2 ghost placement

- **Undo stack: no.** `build_blueprint{by_player = p}` from script left the player's undo stack
  unchanged (count and top item), so Ctrl+Z does not undo a placement; `clear_placement` is the
  undo path. (Spec open question 1.)
- **Build mode.** `normal` is all-or-nothing: one collision and nothing is built. The mod uses
  `forced` (shift-placement): colliding entities are skipped, trees/rocks marked for deconstruction.
- **Positioning.** With `blueprint_snap_to_grid = {1,1}` and `blueprint_absolute_snapping = true`,
  a ghost lands at `floor(position) + entity position`, raw: the game does not re-anchor the design
  to its top-left (a rotated design with negative positions proved it). The mod builds at
  `floor(origin)`, so each entity lands at `origin + position`. Rotation (`direction` 0/4/8/12) is applied by the mod first.
- **Permissions.** Admins may always place; `FACTORIO_PLACE_ALLOW` (comma-separated names) adds
  players. Go sends the list as `allow` on every placement call and the mod enforces it.
- **gopher-lua quirk.** `x, y = -y, x` assigns left to right in gopher-lua (real Lua evaluates the
  right side first). Avoid swap-style multiple assignment in mod code.

## Deconstruction

- **Unit numbers don't identify entities.** `game.get_entity_by_unit_number` returns nil for an
  assembler: it only finds prototypes flagged `get-by-unit-number`. Targets are `{name, position}`
  from `find_entities`, resolved with `surface.find_entity` on the player's surface.
- `order_deconstruction(force, player)` / `cancel_deconstruction(force, player)` behave like the
  deconstruction planner; only the player's own force's minable entities are marked.

## Integration suite

`scripts/integration.sh` runs headless Factorio 2.1.25 (`factoriotools/factorio`, arm64 image,
x64 server under emulation) in podman with the mod and a fresh base-game map. It checks the
RCON contract through the real mod (player-free calls and `player_not_found`) and the game-API
behaviour the mod relies on: snapped `build_blueprint` anchoring (rotated/negative designs too),
forced-mode skipping, `find_entity` + deconstruction, item-flow units, and `table_to_json({})`.

- The server rejects a `server-settings.json` missing any key; the suite starts from the image's
  example file and overrides `auto_pause = false` (no players join, so the game must tick).
- **Headless charting:** with no player connected, `force.chart` / `chart_all` never mark chunks
  charted on the 2.1.25 headless image, so the charted=true path is skipped there. The live dev
  server charts normally.

## Game blueprint library: live check (2.1.25 headless)

Run with `FMCP_LIBRARY_SAVE=<save> scripts/integration.sh` (the save is copied, never modified;
the soft-mod is injected or stripped in the copy). Checked against a 3-record library (blueprint
with recipes, a book holding a 1622-entity blueprint, a deconstruction planner).

- **No scripted seeding:** `game.blueprints` is a read-only `LuaRecord[]`; there is no method to add
  a record (assigning to the array only changes a copy). Records exist only in saves made in the client.
- Confirmed: `game.blueprints` iterates with `ipairs` (no gaps, `valid` set); `rec.contents` of a book
  is keyed by the in-book index; field reads (`blueprint_description`, entity counts) on records work;
  `export_record()` then `import_stack()` returns 0 and keeps recipes and wires (`wires` is the
  BlueprintEntity field name, summary.wires and per-entity wires seen live); `collision_box` has
  `left_top`/`right_bottom`.
- Anchoring: with absolute 1x1 snapping ghosts land at `floor(origin)+position` and keep recipes
  (read back by blueprinting the ghosts; ghosts themselves have no `.recipe`; `get_recipe()` throws).
  **Rotation differs from designs:** `build_blueprint{direction}` turns the design about the centre
  of the build tile ((x,y) -> (1-y,x) for East), whereas design placement turns about the tile corner
  ((x,y) -> (-y,x)). `place_library` shifts the build tile by (-1,0), (-1,-1), (0,-1) for East, South,
  West so both agree.
- Bug found: the library root had no checksum, so a known root checksum never short-circuited a listing;
  fixed (the root checksums its children like a book).
- Placement needs a connected player, so the integration test replays placement's copy-and-build
  sequence on the live record (`import_stack` + `build_blueprint`); `record_changed`, `unchanged` and
  the player-bound paths are covered by the Lua contract stubs.
- Listing cost (RCON round trip about 14 ms): the whole 3-record library lists in about 21 ms; the 1622-entity
  blueprint (19.8 KB export) adds about 9 ms for export plus the byte-loop checksum, roughly 0.45 ms per KB.
  A 200-record library of mixed size would take 100 ms to a few hundred ms cold. It could not be
  measured directly (no way to seed 200 records).
- Checksum cost: the hash now reads 16 bytes per `string.byte` call and reduces mod 2^32 once per 4 bytes
  (exact in doubles, so every checksum is unchanged). Micro-benchmark in gopher-lua over a 100 KB string:
  18.7 ms byte-at-a-time, 10.2 ms with 64-byte chunks copied into a table, 8.3 ms with the 16-byte
  unrolled read that shipped (about 2.2x). Factorio's Lua should gain similarly (fewer calls and
  modulo operations per byte); `export_record()` itself is unaffected.
- Follow-up (not done, no protocol change needed now): if a real library is still slow to list, apply
  the spec's depth/byte-budget fallback (skip checksums below depth 1 or beyond a byte budget, compute
  them on inspect) and cache by checksum in Go.
- `os` is not available in `/sc`; time from Go.

## Version reporting

`get_version` reports `server` (the Go `Version` constant, also the first line of the server
instructions), `game` (`script.active_mods["base"]`), `mod` and `space_age` (`active_mods["space-age"]`).
`mod` is `active_mods["factorio-ai-assistant"]` when loaded as a mod; the embedded soft-mod is not in
`active_mods`, so it falls back to `BRIDGE_VERSION` in `fmcp/version.lua`, which a Go test keeps
equal to `info.json`. If RCON fails the tool still returns `server`, with `error`.

## Game state reads: live check (2.1.25 headless)

`integration/state_test.go`. With no player connected every new function (`machine_status`,
`inspect_entities`, `get_selected`, `list_trains`, `list_train_stops`, `list_map_tags`,
`trace_circuit_network`, `list_electric_networks`) answers `player_not_found`
(`TestStateReadsNeedPlayer`); the probes replay each module's API reads in raw `/sc` on seeded
entities. `LuaPlayer.selected` / `opened` (get_selected) need a connected player and are not probed.
Every finding below is asserted by the suite unless marked *(logged)*.

- **Wire connector ids:** `circuit_red=1`, `circuit_green=2`, `combinator_input_red=1`,
  `combinator_input_green=2`, `combinator_output_red=3`, `combinator_output_green=4`, `pole_copper=5`
  (`power_switch_left_copper=5`, `power_switch_right_copper=6`). Ids repeat across kinds, as
  `view.circuit_connectors` assumes. `defines.wire_type`: `copper=1`, `red=2`, `green=3`.
- **Circuit reads:** `get_circuit_network(id)` works on a constant combinator, pole, chest and both
  sides of an arithmetic combinator. Input and output are different networks (the output shares its
  id with the chest wired to it). `signals[i].signal` is `{type = "virtual", name = "signal-A"}` with
  `quality` nil *(logged if that changes)*; `signals` is nil on a network with no values (an unpowered combinator's output).
  An arithmetic combinator's `get_wire_connectors(false)` keys are exactly 1..4.
- **Unwired connector:** `get_wire_connector(id, false)` returns **nil** on a chest that was never
  wired (`get_wire_connectors(false)` is empty), while a pole always exposes `circuit_red`/`circuit_green`
  (connection_count 0 when unwired). Fixed: `trace_circuit_network` now returns the no-network shape
  (members = [start], signals {}) instead of `bad_request`; fixture `no_connector` became `ok_unwired`.
  `bad_request` stays only for a connector side the type lacks (`combinator_input` on a chest). No
  prototype test tells "can never be wired": `get_max_circuit_wire_distance()` is 9 even for a pipe or
  stone furnace, so an unwireable entity also traces as a one-member network.
- **Wire walk:** `connector.connections[i]` is `{target = LuaWireConnector, origin = 1}`; `target.owner`,
  `target.wire_connector_id` and `target.wire_type` read as the trace expects. A pole's copper wires sit
  on its `pole_copper` connector only, never among `circuit_red` connections; the copper skip is defensive.
- **Machines:** an assembler with no pole at all reports `status = no_power` (not
  `not_plugged_in_electric_network`). `get_recipe()` returns `LuaRecipe, LuaQualityPrototype` (`.name`
  `iron-gear-wheel`, `normal`). Assembler inventory names by index: 1 nil, 2 `crafter_input`,
  3 `crafter_output`, 4 `crafter_modules`, 5-6 nil, 7 `assembling_machine_dump`, 8 `crafter_trash`;
  stone furnace: 1 `fuel`, 6 `burnt_result`. `get_contents()` entries have string `quality`.
  `crafting_progress`/`products_finished` read on both. A furnace picks its recipe a tick after input
  arrives; `previous_recipe` is nil until it has run out, then a plain table
  `{name = LuaRecipePrototype, quality = LuaQualityPrototype}` (`view.id_name` reads both).
  `crafting_progress` / `products_finished` are asserted to be numbers, not their values.
- **Chest:** inventory name `chest`; `supports_bar()` true; unset `get_bar()` = 33 for 32 slots
  (slots+1, as documented), so `inspect_entities` omits `bar` unless it is at most `slots`;
  `count_empty_stacks(false, false)` works; status `normal`; `electric_network_id` and
  `electric_buffer_size` nil.
- **Fluids:** `get_fluid_contents()` = `{water = 100}` on a storage tank. `LuaEntity.fluidbox` throws
  ("doesn't contain key fluidbox"), confirming fluid temperature cannot be reported *(logged if
  that changes)*.
- **Trains:** `game.train_manager.get_trains{surface, force}` and `get_train_stops{surface, force,
  station_name}` work (an unknown name gives `{}`). A new train is `manual_control`, `manual_mode`
  true, `group` "" (not nil), `locomotives.front_movers`/`back_movers` are arrays. With no schedule,
  `get_schedule().get_records()` is `{}` (not nil) and `current` is 1; `current` is 1-based
  (`go_to_station(2)` gives 2); `record.station` is the stop name. `get_contents()` is
  `{name, quality, count}[]`, `get_fluid_contents()` `{}`. Unset `trains_limit` = 4294967295
  (`trains.NO_LIMIT`); `get_train_stop_trains()` includes a train that only has the stop in its
  schedule. A stop off the rail reports status `not_connected_to_rail`.
- **Map tags:** unlike charting, `force.add_chart_tag` works headless on an uncharted chunk.
  `find_chart_tags(s[, area])` returns it with `tag_number` 0 for the first tag (Go keeps 0, no
  omitempty), `icon = {type, name}`, `last_user` nil for a scripted tag.
- **Electric:** connected poles share `electric_network_id`, a separate pole gets another; an
  assembler in reach shares it too but `is_connected_to_electric_network()` is false on a network
  with no source. `electric_network_statistics` is a `LuaElectricNetworkFlowStatistics` with
  `input_counts`/`output_counts` tables; `get_flow_count{name, category, precision_index, count}`
  with an entity name does not error *(logged: its value)*; that an unknown name throws is from
  development, not the suite.

## Game state reads: spec changes and follow-ups

Fields of the game-state-reads spec that were dropped or changed:

- Lookup by `unit_numbers` (inspect) and `unit_number` (trace) became `{name, position}` targets:
  `get_entity_by_unit_number` only finds prototypes flagged `get-by-unit-number`.
- `machine_status` examples are positions (the group key gives the name), not unit numbers, for
  the same reason.
- Electric `satisfaction`: no such API; dropped.
- Fluid `temperature`: `LuaEntity.fluidbox` throws in 2.1 (live check above); fluids come from
  `get_fluid_contents()` (name to amount) only.
- Stop "circuit-set status": no per-stop attribute (`limit_set_by_control_behavior` is a filter
  only); the stop's `status` name (e.g. `disabled_by_control_behavior`) stands in.
- Inventory `bar` is omitted when unset rather than reported as slots+1.

Behaviour worth knowing:

- `trace_circuit_network` hides members of other forces (and in uncharted chunks), counting them
  in `hidden`; that is stricter than inspect's identity-plus-force rule. The walk follows every
  wire, so it crosses radar-linked networks too.
- An unwired connector and an entity that can never be wired both trace as a one-member network
  (no prototype test tells them apart; see "Unwired connector" above).
- `get_selected`'s `selected`/`opened` reads and the charted-chunk visibility rule are proven only
  by the Lua contract stubs: the headless server has no player and does not chart.

Follow-ups (not done):

- Combinator and control-behaviour settings (decider/arithmetic conditions, constant combinator
  slots, inserter filters and circuit conditions).
- Train schedule wait conditions.
- Fluid temperatures, if a fluidbox read becomes available.
- Electric satisfaction, if an API appears.
- Unit-number lookup, if more prototypes gain the `get-by-unit-number` flag.
