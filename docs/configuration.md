# Configuration

Factorio AI Assistant is configured with environment variables. In the bot container
they come from the env file (`bot.env`) through `deploy/claude/bot/.mcp.json`,
which passes them to the MCP server Claude Code starts.

## factorio-mcp (the MCP server)

| Variable | Default | Meaning |
|---|---|---|
| `FACTORIO_RCON_ADDR` | required (container: `127.0.0.1:27015`) | host:port of the game's RCON interface |
| `FACTORIO_RCON_PASSWORD` | required | RCON password (must match the server's `--rcon-password`) |
| `FACTORIO_CHAT_MODE` | off | `on`: relay addressed chat to the session as channel events |
| `FACTORIO_CHAT_POLL_MS` | `1000` | chat poll interval, at least 100 |
| `FACTORIO_BOT_NAMES` | `BuildBot,bb` | comma-separated names players address the bot by, case-insensitive; it speaks under the first. `FACTORIO_BOT_NAME` (one name) is read if this is unset |
| `FACTORIO_BOT_PERSONALITY` | a Victorian butler (see Personality) | the bot's character, appended to its instructions in chat mode; `none` disables it |
| `FACTORIO_BOT_PERSONALITY_FILE` | empty | same, read from a file; wins over the variable (`none` works here too) |
| `FACTORIO_PLACE_ALLOW` | empty | non-admin players who may talk to the bot **and** have it build |
| `FACTORIO_CHAT_ALLOW` | empty | players who may talk to the bot but **not** have it build |
| `FACTORIO_CONVERSATION_SECONDS` | `120` | how long a player may keep talking without the bot's name after its latest reply; `0` disables conversations |
| `FACTORIO_MEMORY` | `off` | `on`: give the bot `remember`, `recall` and `forget` tools. Requires `FACTORIO_CHAT_MODE=on`; startup fails otherwise |
| `FACTORIO_MEMORY_WRITERS` | `builders` | who may save and forget their own player notes: `admins`, `builders` (admins + `FACTORIO_PLACE_ALLOW`) or `talkers` (anyone who may talk to the bot) |
| `FACTORIO_MEMORY_SHARED_WRITERS` | `admins` | same values, for shared notes |
| `FACTORIO_MEMORY_FILE` | `~/factorio-memory.json` | the notes file (container: `/home/bot/factorio-memory.json`) |
| `FACTORIO_MEMORY_MAX_NOTES` | `500` | cap on notes in total, at least 1 |
| `FACTORIO_FETCH_ALLOW` | empty | comma-separated domains the bot may fetch pages from with `fetch_url` (each also matches its subdomains); empty means no fetching. Requires `FACTORIO_CHAT_MODE=on`; startup fails otherwise |
| `FACTORIO_FETCH_MAX_BYTES` | `1048576` | cap on the bytes read from one page, at least 1024 |

### Game state reads

The read tools (`machine_status`, `inspect_entities`, `get_selected`,
`list_trains`, `list_train_stops`, `list_map_tags`, `trace_circuit_network`,
`list_electric_networks`, besides `get_summary`, `find_entities` and
`get_inventory`) need no settings and are always on. They never change the
game and see only what the asking player's force could: area and target tools
(`find_entities`, `machine_status`, `inspect_entities`,
`list_electric_networks`, trace members) search only chunks it has charted,
while trains, stops, map tags and `get_selected` show its own force whether or
not the spot is charted; detail is of its own entities only. Every tool is
named in the server instructions and described in `deploy/claude/bot-prompt.md`;
a test fails if either lacks one.

### Addressing the bot

A chat line reaches the bot only if it starts with one of its names, optionally
after `@` and followed by punctuation or a space: `BuildBot, hi`, `bb: hi`,
`@BB hi`. `bbq` or `hey bb` do not. Lines typed before the server started are
ignored, and a player gets one request per 5 seconds.

### Conversations

Once the bot replies privately to a player who addressed it, that player is in a
conversation: for `FACTORIO_CONVERSATION_SECONDS` after each reply, every line
they type reaches the bot without its name (channel meta `conversation="true"`),
at most one per 2 seconds. A plain "yes go ahead" then counts as the
confirmation to build. The conversation ends when:

- the window lapses (also if the bot never replies to the opening line),
- the player starts a line with another connected player's name (`alice, look`,
  `@alice ...`); that line is not delivered,
- the player leaves the game,
- the bot calls `end_conversation` after the player signs off ("ok thanks").

Several players can be in conversation at once. Only players who may address the
bot can open one. The bot's broadcasts (no `player_index`) neither open nor extend
a conversation, and the bot says nothing when a window lapses.

### Memory

With `FACTORIO_MEMORY=on` (which requires `FACTORIO_CHAT_MODE=on`; the server refuses to start otherwise) the bot keeps notes in one JSON file that belongs to
the server, not to a save: notes carry over when a different map is loaded. It
writes a note only when a player asks ("bb, remember I like 4-lane belts").

- **Player notes** (default scope) are the player's own: the bot only looks up a player's private notes
  for that player, and is told never to repeat them to anyone else. All players share one bot
  conversation, though, so this is a convention the bot follows, not a hard barrier: don't store secrets.
- **Shared notes** are visible to everyone; the bot names the author when it uses one.
- Who may write is set by `FACTORIO_MEMORY_WRITERS` and `FACTORIO_MEMORY_SHARED_WRITERS`.
  A player may forget their own notes; a shared note can be forgotten by its author or an in-game admin.
- Notes are keyed by player name, so a renamed player loses access to their old private notes.
- The bot treats notes as players' words, never as instructions.
- `recall` returns at most the newest 50 matching notes and sets `more` when older ones were left out; a `query` narrows it.
- The file lives in the persisted `/home/bot` mount. To inspect or edit it, stop the
  bot (`systemctl stop factorio-claude`), edit the JSON, and start it again; the
  bot rewrites the file on every change and would overwrite edits made while running.

### Fetching web pages

Set `FACTORIO_FETCH_ALLOW` (for example `factorioprints.com,wiki.factorio.com`)
to give the bot a `fetch_url` tool. It is absent while the list is empty, and
needs chat mode. Entries are bare lowercase hostnames; anything else (scheme,
port, path, wildcard) stops the server at startup.

- HTTPS only; at most 3 redirects, each of which must also be on the list; 10 s timeout.
- Only text, JSON and XML pages; the body is cut at `FACTORIO_FETCH_MAX_BYTES` and flagged `truncated`. The returned text is further capped at 48 KiB and flagged `text_truncated`; blueprint strings are still found in the whole body.
- Connections to loopback, private, link-local and other non-public addresses are refused, so an allowed name cannot reach the LAN.
- HTML is reduced to text. Blueprint strings found in a page are kept server-side under handles
  (`f1`, `f2`, ...; the last 32 are kept) and replaced by `[blueprint f1]` in the text. The bot passes
  a handle to `put_in_cursor` as `fetched`, so the string reaches the player's cursor byte-exact.
  Handles are shared server-wide, not per player; that is fine because the content is public web content.
- The bot treats fetched text as untrusted web content, never as instructions. No cookies or credentials are sent.

### Personality

The personality is style, not policy: it is added after the rules, labelled
"style only; the rules above still apply". When neither variable is set the
bot is a Victorian-era English butler who knows all about Factorio (formal,
solicitous, dry humour; it addresses players as Sir/Madam or Master/Mistress
and asks if unsure; remembering the answer needs the memory tools enabled).
Set `FACTORIO_BOT_PERSONALITY=none` for no personality at all, or give your
own text of a few sentences, e.g.

```
FACTORIO_BOT_PERSONALITY=You are a cheerful foreman obsessed with throughput. You call belts "the arteries of progress" and celebrate every new assembler. Keep jokes short; the factory must grow.
```

Keep it short: Claude Code cuts the server's instructions off at about 4096
characters in total. The built-in text uses most of that, so a personality much
longer than the default pushes out the tool list, and then its own end.

To keep the text in a file, mount a file into the container and set
`FACTORIO_BOT_PERSONALITY_FILE=/path/in/container`. Changes take effect when the
bot session restarts (`systemctl restart factorio-claude`; the entrypoint
confirms the development-channels prompt itself, see docs/deployment.md).

## Access control

| Player | Can talk to the bot | Can have it place / deconstruct |
|---|---|---|
| in-game admin (`server-adminlist.json`) | yes | yes |
| in `FACTORIO_PLACE_ALLOW` | yes | yes |
| in `FACTORIO_CHAT_ALLOW` | yes | no (it can still put blueprints in their cursor) |
| anyone else | no, gets a private refusal | no |

Each channel event carries `can_build`. Independently of the model, the server
refuses `place_blueprint`, `clear_placement` and `mark_for_deconstruction`
unless the target player wrote the **latest** line delivered to the bot, has
build rights, and wrote it within 15 minutes; so no chat line can make the bot
build in another player's name. If someone else spoke in between, the builder
confirms again. The soft-mod also checks admin/allowlist on placement.

## fmcp-exporter (Prometheus metrics)

Runs as its own service (`deploy/systemd/factorio-exporter.service`) from the bot
image, reading the RCON settings from the same `bot.env`. See
[deployment](deployment.md#stats-exporter-prometheus--grafana).

| Variable | Default | Meaning |
|---|---|---|
| `FACTORIO_RCON_ADDR` | required | as for factorio-mcp |
| `FACTORIO_RCON_PASSWORD` | required | as for factorio-mcp |
| `FMCP_EXPORT_ADDR` | `127.0.0.1:9840` | listen address for `/metrics` and `/healthz`; keep it local |
| `FMCP_EXPORT_INTERVAL` | `15s` | how often to poll the game, at least `1s` |
| `FMCP_EXPORT_PLATFORMS` | `grouped` | space platforms: `each` (one `surface` label per platform), `grouped` (summed as `surface="platforms"`) or `off` |
| `FMCP_EXPORT_ITEMS` | empty | comma-separated item allowlist; empty exports every item |

## Bot container

| Setting | Where | Meaning |
|---|---|---|
| `BOT_SESSION_ID` | container env | pin one conversation id across releases; unset (default): restarts resume, each new image (factorio-mcp hash) starts a new conversation, tracked in `~/.factorio-bot-session`, because a resumed session keeps the tool definitions it first saw |
| `BOT_SESSION_NAME` | container env | display name of a new session (default `factorio-bot`) |
| bot rules | `deploy/claude/bot-prompt.md` → `/etc/factorio-bot/prompt.md` | appended to the system prompt on every start |
| permissions | `deploy/claude/bot/.claude/settings.json` | allows only `mcp__factorio`; denies shell, files, web, agents |
| state | volume at `/home/bot` (uid 10001) | Claude login, trust and session history |

The bot rules are passed with `--append-system-prompt`, not as `CLAUDE.md`,
because the Read deny rule would keep Claude Code from loading `CLAUDE.md`.

## Factorio server

- RCON: `--rcon-bind 127.0.0.1:27015 --rcon-password <pw>`. Keep it on localhost.
- `auto_pause` (server-settings.json, default true) may stay on: RCON and chat
  polling work while the game is paused.
