# Factorio AI Assistant

**Brings yet another level of automation to the world's greatest automation game.**

Factorio AI Assistant puts an AI building assistant inside a multiplayer Factorio 2.1
game. Players type `BuildBot, why is my nuclear plant not producing?` or
`bb: design me a 12-furnace smelting column` in game chat. The bot reads the
live game state (power, production, inventories, entities near the player),
answers in chat, designs blueprints, checks them with a dry run, puts them in
the player's cursor, or, with the player's go-ahead, places them as ghosts for
their construction bots.

**What it is not:** an AI that plays Factorio for you. It is here to help you
understand the factory you have and improve it yourself. Until you have
construction bots, it is mostly a way to learn the depth of the game; once you
do, it becomes a design assistant too.

**[Get started](docs/getting-started.md)** · [Download](https://github.com/benton/factorio-ai-assistant/releases) · [Configure](docs/configuration.md)

The game side comes as a normal mod, or travels inside the save so that players
need **no mods**. You also run a small companion program and Claude Code next to
the game. Connecting the bot turns off achievements for that save.

This is an unofficial fan project, not affiliated with Wube Software or Anthropic.

## How it fits together

The pieces keep
their technical names: the MCP server binary is `factorio-mcp`, the Lua soft-mod
uses the remote interface `factorio_mcp`; as a mod it is named
`factorio-ai-assistant`.

```
 Factorio server ──RCON (localhost)── factorio-mcp ──MCP stdio── Claude Code session
  save carries the                     Go MCP server              interactive, in tmux;
  fmcp soft-mod                        + chat relay               chat arrives as
  (Lua, scenario script)               (channel events)           channel events
```

1. **Soft-mod** (`mod/factorio_mcp/fmcp/`): Lua that exposes the `factorio_mcp`
   remote interface and records chat. `fmcp-softmod inject` writes it into a
   save's scenario script, so vanilla clients receive it with the map. (The
   same code is also the mod `factorio-ai-assistant`, packaged from `mod/factorio_mcp`.)
2. **factorio-mcp** (`cmd/factorio-mcp`): MCP server over stdio. Its tools call
   the soft-mod over RCON:
   - read the factory: `get_summary`, `find_entities`, `get_inventory`, `get_version` (the
     bot's own factorio-mcp, Factorio and bridge versions),
     `machine_status` (machines by status, with examples and recipes),
     `inspect_entities` (status, recipe, inventories, fluids, circuit signals,
     power, train of chosen entities), `get_selected` (what the player hovers or
     has open), `list_trains`, `list_train_stops`, `list_map_tags`,
     `trace_circuit_network` and `list_electric_networks` (poles by grid), all
     read-only and limited to the player's force and charted chunks;
   - the save's shared Game blueprint library: `list_game_blueprints`,
     `inspect_game_blueprint`;
   - build: `dry_run`, `put_in_cursor`, `place_blueprint`, `clear_placement`
     (`dry_run`, `put_in_cursor` and `place_blueprint` accept a `library_path`
     instead of `entities`; `put_in_cursor` also takes a `fetched` blueprint
     handle), `mark_for_deconstruction`, `cancel_deconstruction`;
   - chat: `say`, `end_conversation` (chat mode);
   - opt-in: the memory tools `remember`, `recall` and `forget` (chat mode,
     `FACTORIO_MEMORY=on`) and `fetch_url` (chat mode, `FACTORIO_FETCH_ALLOW`).

   The server instructions list every enabled tool with what it is for. In
   chat mode it polls game chat and forwards lines addressed to the bot as
   Claude Code channel events.
3. **Claude Code session**: an interactive session started with
   `--dangerously-load-development-channels server:factorio` (channels are a
   research preview and only reach interactive sessions). In production it runs
   in a container whose only tools are the game tools.

Who may talk to the bot, and who may have it build, is set by admins and two
allowlists; building is bound to the player who asked (see
[configuration](docs/configuration.md#access-control)).

## Documentation

- [Getting started](docs/getting-started.md): from download to the first chat line
- [Configuration](docs/configuration.md): every environment variable, bot names and personality, access control
- [Deployment](docs/deployment.md): Linux (systemd + Docker), macOS, Windows; soft-mod upgrades and rollback
- [Releasing](docs/releasing.md): versions, packages, GitHub and the mod portal
- Design: [v1 remote interface](docs/design/v1-remote-interface-spec.md), [v2 light spec](docs/design/v2-light-spec.md); findings: [notes](docs/notes.md)
- Plans: [conversation windows](docs/plans/2026-12-17-conversation-windows.md), [Prometheus stats export](docs/plans/2026-12-17-prometheus-stats-export.md)

## Layout

```
cmd/factorio-mcp      MCP server (stdio) + chat relay
cmd/fmcp-softmod      inject/remove the soft-mod in a save
cmd/fmcp-release      package the mod zip and the companion archives
cmd/fmcp-rcon         dev tool: send one RCON command
internal/domain       value objects, GamePort, blueprint encoding, typed errors
internal/adapter/rcon GamePort over RCON (own Source RCON client)
internal/chat         chat relay: addressing, allowlists, rate limit, act binding
internal/mcpserver    MCP tool handlers, channel transport, instructions
internal/release      what goes into each package
internal/softmod      save rewriting for fmcp-softmod
mod/factorio_mcp      Lua: control.lua (mod entry) loads fmcp/init.lua (event_handler lib)
contract/             golden fixtures + Lua stub worlds; Go and Lua suites both read them
deploy/local          start-bot.sh, for running the bot without a container
deploy/claude         bot container: Containerfile, entrypoint, bot prompt, .mcp.json
deploy/systemd        factorio-claude.service
deploy/release        release script, sudoers and sshd snippets for CI deploys
scripts/              devserver.sh (local headless server), integration.sh (podman)
```

## Test

```
go test ./...                          # domain, handlers, relay, injector; Go + Lua against every fixture
scripts/integration.sh                 # headless Factorio 2.1.25 in podman, packaged mod zip in mods/
FMCP_SOFTMOD=1 scripts/integration.sh  # same, soft-mod injected into the save, empty mods/
```

Integration needs `podman machine start`; `FMCP_KEEP=1` leaves the container up.

`FMCP_LIBRARY_SAVE=<path to a save>` runs `TestGameLibraryRoundTrip` against that save's
"Game blueprints" library (it needs a blueprint with recipes; books and wires are used when present).
The save is copied into the container, never modified or committed (a script cannot add library
records, so the save must be made in the game client). The tests that assume a fresh map are
skipped in that mode, and the library test skips when the variable is unset.

## Develop against a local server (macOS Steam build)

```
SAVE=current scripts/devserver.sh     # RCON 127.0.0.1:27115, password "dev", game port 34297
go build -o .dev/fmcp-rcon ./cmd/fmcp-rcon
FACTORIO_RCON_ADDR=127.0.0.1:27115 FACTORIO_RCON_PASSWORD=dev \
  .dev/fmcp-rcon '/sc rcon.print(remote.call("factorio_mcp","poll_chat","{\"after\":0}"))'
```

Inject the soft-mod into the dev save first (`go run ./cmd/fmcp-softmod inject .dev/saves/current.zip`),
or link `mod/factorio_mcp` to `.dev/mods/factorio-ai-assistant` to work on it as a mod, never both:
the remote interface would register twice. Lua changes need a server restart
(and a re-inject for the soft-mod).

## Building from source

Build with the checked-in `vendor/` folder (Go's default here). It includes the
blueprint library `bentonroberts.com/factorio/tools`, which is not published
separately, so `go mod tidy` and `go mod vendor` do not work from a clone.

## License

MIT, see [LICENSE](LICENSE).
