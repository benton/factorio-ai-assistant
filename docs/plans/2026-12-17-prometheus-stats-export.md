# Design: Prometheus stats export (+ Grafana dashboard)

Goal: the numbers behind Factorio's statistics panels (production, consumption, power,
pollution, research, kills, rockets) are collected continuously and scraped by Prometheus;
Grafana shows them, SPM front and centre.

## Shape
- New command `fmcp-exporter` (same module, same image): polls the game over RCON every 15 s
  (configurable), keeps the latest snapshot in memory, serves `/metrics` (and `/healthz`).
  Scrapes never touch RCON, so many scrapers cost nothing and a slow game can't stall them.
- Runs as its own service on the game host (`factorio-exporter.service`, `--net host`, bot.env for the
  RCON password), independent of the bot session: it can restart on every release.
- Why not inside factorio-mcp: that process lives and dies with the Claude session.

## Game side (soft-mod)
- New remote function `get_stats`: one compact JSON for all surfaces of the player force:
  item and fluid production/consumption **cumulative totals** per surface and quality
  (`LuaFlowStatistics.input_counts/output_counts`), pollution by source, kills, built
  entities, rockets launched, research (current tech + progress, techs done), evolution
  factor per surface, players online, game tick.
- Power: per electric network, current production/consumption by entity type and
  satisfaction (reuse the get_summary power code).
- Contract fixture + stub world as for every function; needs a soft-mod re-inject (the
  release script already does that when the Lua changes).

## Metrics (counters stay counters, so Prometheus computes rates)
- `factorio_item_produced_total` / `_consumed_total` {surface, item, quality}
- `factorio_fluid_produced_total` / `_consumed_total` {surface, fluid}
- `factorio_pollution_emitted_total` / `_absorbed_total` {surface, source}
- `factorio_power_production_watts` / `_consumption_watts` {network, entity}, `factorio_power_satisfaction` {network}
- `factorio_research_progress` {tech}, `factorio_technologies_researched`, `factorio_rockets_launched_total`
- `factorio_kills_total` {entity}, `factorio_evolution_factor` {surface}, `factorio_players_online`, `factorio_game_tick`
- Exporter health: `factorio_up`, `factorio_poll_duration_seconds`, `factorio_poll_errors_total`.
- Game time, not wall time: a paused game (auto_pause) shows flat counters; reloading an older
  save looks like a counter reset, which `rate()` already handles.
- Cardinality guard: skip all-zero series; optional item allowlist; platforms grouped by
  default (`FMCP_EXPORT_PLATFORMS=each|grouped|off`): Space Age can have many surfaces.

## Grafana dashboard (`deploy/grafana/factorio.json`, provisioned)
- Header stats: SPM (science packs consumed per minute), rockets, research in progress + %,
  players online, evolution.
- Production: top items produced/consumed per minute; produced vs consumed for `$item`
  (deficit shaded red); variables `$surface`, `$item`, `$quality`.
- Power: production by source stacked vs consumption, satisfaction; brownout annotations.
- Pollution by source, kills, build counts. Dark theme, Factorio orange accents.

## Ops / config
- Env: `FMCP_EXPORT_ADDR` (default 127.0.0.1:9840, keep it local), `FMCP_EXPORT_INTERVAL` (15s).
- Host: add the scrape target to the local Prometheus; import the dashboard into Grafana.
- Release script: restart factorio-exporter after staging the image (never the bot).

## Tests
- Go: snapshot → exposition text golden test; zero-series skipping; counter-reset handling;
  poll error keeps last snapshot and sets `factorio_up 0`.
- Lua: contract fixtures for `get_stats`. Live: compare a few values with the in-game panel.

## Decisions
- Bind on localhost only (`127.0.0.1:9840`): a Prometheus on the same host is the only scraper.
- No per-player stats: everything is per force/surface.
