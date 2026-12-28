# Factorio MCP v1 remote interface spec

Dec 17, 2026 · Benton

## Scope and architecture

v1 lets a chatbot operate Factorio: query game state, co-design a blueprint with the player, and drop it into the player's cursor for manual placement.

- **In scope:** read-only queries, JSON entity-list design, dry-run placement checks, blueprint-to-cursor.
- **Out of scope (v2):** bot-placed ghosts via `build_blueprint`, rendering-API previews, cheat/instant placement, event streaming via `script-output`.

The Factorio mod cannot open sockets, so it is not the MCP server. A Lua mod exposes a `remote.add_interface("factorio_mcp", ...)` interface. A Go MCP server calls it over RCON with `/sc rcon.print(remote.call("factorio_mcp", "<fn>", <json>))` and parses the JSON reply. RCON requires a headless server or a client hosting multiplayer.

```mermaid
flowchart LR
  Bot[AI chatbot] -- MCP --> H
  subgraph Go[Go MCP server]
    H[MCP tool handlers] --> D[Domain + GamePort] --> A[RCON adapter - gorcon]
  end
  subgraph F[Factorio server + mod]
    R[remote.add_interface] --> L[Lua modules] --> G[Factorio game API]
  end
  A -- RCON --> R
```

The RCON adapter and the remote interface are the contract boundary; everything on either side is unit-tested against fakes.

## Response envelope and conventions

The mod targets Factorio 2.0 only; 1.1 is not supported. Every remote function takes one JSON string argument and returns one JSON string, serialised with `helpers.table_to_json`.

```json
{"v": 1, "ok": true, "data": { }}
{"v": 1, "ok": false, "error": {"code": "cursor_busy", "message": "..."}}
```

- `v` is the contract version. Go refuses to run if `v` differs from its expected major.
- Every call that touches a player takes `player_index`. RCON implies multiplayer.
- Positions are `{"x": float, "y": float}` in tile coordinates. Areas are `{"left_top": pos, "right_bottom": pos}`.
- Directions use the 16-way `defines.direction` integers (Factorio 2.0): north 0, east 4, south 8, west 12.
- Every list response is capped by `limit` (default 200, max 1000) and reports `truncated: true` when cut.
- Rates are per minute, computed over the last 60 seconds of production statistics.
- Functions are pure reads except `put_in_cursor`. None mutate the map.

## Remote interface functions

Five functions make up v1. Four are reads; `put_in_cursor` is the only write.

| Function | Params | Returns (`data`) | Mutates |
| --- | --- | --- | --- |
| `get_summary` | `player_index`, `surface?` | research (current, progress, queue), power (production/consumption kW per network, satisfaction), top N item production/consumption rates | No |
| `find_entities` | `player_index`, `area`, `name?`, `type?`, `limit?` | list of `{unit_number, name, type, position, direction}`, `truncated` | No |
| `get_inventory` | `player_index` | `{item_name: count}` for main inventory, plus cursor contents | No |
| `dry_run` | `player_index`, `entities[]`, `origin` | per entity `{index, placeable, reason?}`; `missing_items: {name: count}` | No |
| `put_in_cursor` | `player_index`, `blueprint_string` | `{entity_count}` | Cursor only |

### get_summary

Rolls up state the model needs to orient itself. It reports one surface per call: the player's current surface by default, or the named `surface` (e.g. `vulcanus`), to keep MCP traffic small. Power is grouped by electric network ID. Production rates come from `force.get_item_production_statistics(surface)`, top 20 by default.

### find_entities

Wraps `surface.find_entities_filtered`. `area` is required to bound output; reject areas larger than 512×512 tiles with `area_too_large`.

### get_inventory

Returns counts from `defines.inventory.character_main`. Used by `dry_run` and by the model to check feasibility.

### dry_run

Input is the domain JSON entity list only; blueprint strings are not accepted:

```json
{"player_index": 1, "origin": {"x": 100, "y": -40},
 "entities": [{"name": "transport-belt", "position": {"x": 0.5, "y": 0.5}, "direction": 4}]}
```

Each entity is checked at `origin + position` with `surface.can_place_entity{build_check_type = defines.build_check_type.manual}`. Reasons: `collision`, `unknown_entity`, `out_of_map`. Missing items are summed against `get_inventory`. Advisory only, since the player chooses the final placement.

### put_in_cursor

Fails with `cursor_busy` if `player.cursor_stack.valid_for_read`. Otherwise `cursor_stack.import_stack(blueprint_string)`; a non-zero result maps to `invalid_blueprint`. The player then sees the native hover preview and places it themselves. It works in remote (map) view, the preferred way to place large blueprints accurately; placement there lays ghosts. It requires a usable cursor stack, not a character. Integration tests cover the remote-view case.

## Error codes

Error codes are stable strings; Go maps each to a typed domain error.

| Code | Raised by | Meaning |
| --- | --- | --- |
| `bad_request` | all | JSON argument missing, malformed, or wrong type |
| `player_not_found` | all with `player_index` | no such player, or player not connected |
| `no_character` | `get_inventory`, `dry_run` | player has no character (editor, god mode, dead) |
| `area_too_large` | `find_entities` | area exceeds 512×512 tiles |
| `cursor_busy` | `put_in_cursor` | cursor already holds an item |
| `invalid_blueprint` | `put_in_cursor` | `import_stack` rejected the string |
| `internal` | all | Lua error caught by `pcall`; message carries the traceback |

Transport failures (RCON auth, timeout, connection reset) never reach the envelope. The Go adapter raises them separately.

## Go domain, port and testing

The domain is pure Go with no RCON or MCP imports; adapters depend inward.

- **Domain:** value objects `Position`, `Direction`, `Area`, `Entity`, `Blueprint`. `Blueprint.Encode()` produces the string: JSON → zlib → base64, prefixed with version byte `0`.
- **Port:** `GamePort` interface, one method per remote function.
- **Adapter:** `rcon.Game` implements `GamePort` using gorcon; it builds the `/sc` command, unwraps the envelope, checks `v`, and maps error codes. Connection settings come from env vars `FACTORIO_RCON_ADDR` and `FACTORIO_RCON_PASSWORD`, set in the MCP client's server config; there is no config file.
- **MCP layer:** thin tool handlers on the official Go MCP SDK. They validate input, call the port, and format results.

```go
type GamePort interface {
    Summary(ctx context.Context, p PlayerIndex) (Summary, error)
    FindEntities(ctx context.Context, p PlayerIndex, q EntityQuery) (EntityPage, error)
    Inventory(ctx context.Context, p PlayerIndex) (Inventory, error)
    DryRun(ctx context.Context, p PlayerIndex, bp Blueprint, origin Position) (DryRunReport, error)
    PutInCursor(ctx context.Context, p PlayerIndex, bp Blueprint) error
}
```

Testing runs in three layers:

1. **Go unit:** domain tests (encoding round-trips against known blueprint strings), handlers against a fake `GamePort`, adapter against a fake RCON client fed golden envelope JSON.
2. **Lua unit:** busted on plain modules, with `game`, `surface` and `player` stubbed. The `remote.add_interface` file only wires modules together.
3. **Contract and integration:** golden JSON fixtures shared by both sides, one per function and error code. A small suite runs the Go adapter against headless Factorio in Docker with the mod loaded.

## Contract fixtures

Golden fixtures are the single source of truth for the RCON JSON contract; both test suites read the same files.

Layout: `contract/fixtures/<function>/<case>.json`, each a request/response pair:

```json
{"request": { }, "response": {"v": 1, "ok": true, "data": { }}}
```

- **Lua (busted):** call the module with `request` against stubbed game objects; assert the decoded output equals `response`.
- **Go (adapter):** assert the `/sc` command built from `request`; feed `response` through a fake RCON client; assert the resulting domain value or typed error.
- Comparison is on decoded JSON, never raw strings, so key order and float formatting don't matter.
- A contract change edits the fixture first; both suites go red until each side catches up.

Minimum case set for v1:

| Function | Cases |
| --- | --- |
| `get_summary` | `ok_current_surface`, `ok_named_surface`, `player_not_found` |
| `find_entities` | `ok_filtered`, `ok_truncated`, `area_too_large`, `bad_request` |
| `get_inventory` | `ok`, `no_character` |
| `dry_run` | `ok_all_placeable`, `collision`, `unknown_entity`, `missing_items` |
| `put_in_cursor` | `ok`, `ok_remote_view`, `cursor_busy`, `invalid_blueprint` |
| (any) | `version_mismatch` (Go only: response with `v: 2`), `internal` |

Example, `dry_run/collision.json`:

```json
{
  "request": {"player_index": 1, "origin": {"x": 100, "y": -40},
    "entities": [
      {"name": "transport-belt", "position": {"x": 0.5, "y": 0.5}, "direction": 4},
      {"name": "transport-belt", "position": {"x": 1.5, "y": 0.5}, "direction": 4}]},
  "response": {"v": 1, "ok": true, "data": {
    "results": [
      {"index": 0, "placeable": true},
      {"index": 1, "placeable": false, "reason": "collision"}],
    "missing_items": {}}}
}
```

Example, `put_in_cursor/cursor_busy.json`:

```json
{
  "request": {"player_index": 1, "blueprint_string": "0eNq..."},
  "response": {"v": 1, "ok": false,
    "error": {"code": "cursor_busy", "message": "cursor holds iron-plate"}}
}
```

## Decisions

- [x] Target Factorio 2.0 only, not 1.1.
- [x] `dry_run` takes the JSON entity list only, not blueprint strings.
- [x] `get_summary` covers one surface per call: the player's current surface by default, any planet by name.
- [x] RCON address and password come from env vars, not a config file.
- [x] `put_in_cursor` works in remote (map) view.
