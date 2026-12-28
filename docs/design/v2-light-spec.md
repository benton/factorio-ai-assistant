# Factorio MCP v2 light spec

Dec 17, 2026 · Benton

## Scope

v2 adds two features on top of the v1 contract: direct ghost placement, and an in-game chat mode where the bot answers players and acts for them.

- The server stays vendor-neutral. The LLM sits behind a domain port, and MCP sampling is the default adapter.
- Every v1 function and envelope rule is unchanged; v2 adds functions and bumps `v` to 2.
- Out of scope: instant (cheat) placement, rendering-API previews.

## Ghost placement

The bot places a blueprint as ghosts at a given position, and the player's construction bots build it.

| Function | Params | Returns (`data`) |
| --- | --- | --- |
| `place_blueprint` | `player_index`, `entities[]`, `origin`, `direction?` | `{placement_id, ghost_count, skipped[]}` |
| `clear_placement` | `player_index`, `placement_id` | `{removed}`: unbuilt ghosts removed |

- The mod imports the string into a script inventory and calls `build_blueprint{surface, force = player.force, position, direction, by_player = player}`.
- It stores the returned ghost entities in `storage.fmcp_placements[placement_id]`; `clear_placement` destroys those still valid as ghosts.
- The MCP tool is marked destructive (`destructiveHint`), so clients prompt before calling it. The bot runs `dry_run` first and confirms with the player.
- Undo: if `by_player` puts the placement on `undo_redo_stack`, players use Ctrl+Z and `clear_placement` stays as the scripted fallback.

## Chat mode

The server listens to in-game chat and replies when a player addresses the bot by name, using the same tools the MCP client has.

Configuration (env, like v1):

| Variable | Default | Meaning |
| --- | --- | --- |
| `FACTORIO_BOT_NAME` | `Claude` | name the bot answers to and prints under |
| `FACTORIO_CHAT_MODE` | `off` | `on` starts the chat loop |
| `FACTORIO_CHAT_POLL_MS` | `1000` | RCON poll interval |

Flow:

1. The mod handles `on_console_chat` and appends `{id, tick, player_index, message}` to a ring buffer in `storage`.
2. Go polls `poll_chat{since_id}` over RCON and keeps messages addressed to the bot: a leading `name`, `@name` or `name,`, case-insensitive.
3. Go sends the message, recent per-player context and the tool list to the LLM port.
4. Tool calls run through the `GamePort` as the addressing player. Replies go out via `say{text, player_index?}`, which `game.print`s `[name] text` in a fixed colour.

New remote functions: `poll_chat` and `say`. Both use the v1 envelope.

## LLM port

An MCP server never calls a model itself, so chat mode drives the LLM through a domain port with swappable adapters.

```go
type LLMPort interface {
    Complete(ctx context.Context, conv Conversation, tools []ToolSpec) (Turn, error)
}
```

- **Sampling adapter (default):** sends `sampling/createMessage` to the attached MCP client, which runs whatever model it uses. Requires a connected client that declares the sampling capability.
- **OpenAI-compatible adapter (later):** a base URL plus key covers Ollama, local models and most vendors.
- The Go side runs the tool loop: it executes tool calls from a `Turn` and calls `Complete` again until it gets a final reply, capped at a few iterations.
- With no capable client attached, the bot replies once that it is offline and drops the message.

## Open questions

- [ ] Does `build_blueprint` with `by_player` land on the player's undo stack? Verify in the Docker integration test.
- [ ] Who may make the bot place things: any player, admins only, or a configured allowlist?
- [ ] Do target clients support tool use inside sampling requests, or must the server describe tools in the prompt?
- [ ] Rate limits per player, so chat can't flood the LLM or the RCON link.
- [ ] Does chat mode place ghosts directly, or offer `put_in_cursor` to the addressing player?
