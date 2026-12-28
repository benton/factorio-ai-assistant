# Design: player conversation windows

Goal: after "BuildBot, ..." a player can keep talking without the prefix until the chat
naturally ends: timeout, talking to someone else, or saying they're done.

## Behaviour
- An addressed line from an allowed player opens a conversation for that player (pending).
- The window starts at the bot's first `say` to that player and lasts
  `FACTORIO_CONVERSATION_SECONDS` (default 120). Proposed: every later reply restarts the
  window, so an active chat doesn't expire mid-build (open question 1).
- Inside the window, every line from that player reaches the bot, unprefixed, with meta
  `conversation="true"`; addressed lines behave as today.
- A line that starts with the name of another **connected** player (`alice, look`,
  `@alice ...`, same word-boundary rule as bot names) ends the conversation and is not delivered.
- New MCP tool `end_conversation(player_index)`: the bot calls it when the player signals
  they're done ("ok thanks", "that's enough for now", "never mind"), after a short sign-off.
- Also ends when: the window lapses, the player leaves the game, or a pending conversation
  gets no reply within the window.
- Several players can be in conversation at once; each has their own window.

## Interplay with existing rules
- Only admins/allowlisted players can open one, so unprefixed lines from others stay ignored.
- Rate limit: in-conversation lines use a shorter gap (proposed 2 s) than addressed ones (5 s).
- Build binding (latest line's author may build) is unchanged; a plain "yes go ahead"
  inside the window now counts as the confirmation.

## Changes
- Lua `poll_chat`: page gains `players_online` (names of connected players). Needs a
  re-inject of the soft-mod in production (stop game, back up, inject, start).
- Go relay: `conv map[player]{state, expires}`; `Replied(p)` / `End(p)`; prefix check against
  `players_online` (case-insensitive); expiry on each poll.
- MCP server: `say` with a player_index calls `Replied`; new `end_conversation` tool;
  channel meta `conversation`; instructions: "in a conversation, treat every line as
  addressed to you; call end_conversation when the player wraps up; don't end it for a pause".
- Config + docs: `FACTORIO_CONVERSATION_SECONDS` (0 disables), configuration.md, bot prompt.

## Tests
- Relay: open → pending → reply starts window; unprefixed line delivered inside window,
  ignored after expiry; other-player prefix ends it; end_conversation ends it; leaving ends it;
  two players' windows independent; disabled at 0.
- Contract fixture for `players_online`; channel meta; tool registration.
- Live check on the dev server with two clients, then production.

## Open questions
1. Window restarts on each bot reply (proposed), or fixed 2 min from the first reply only?
2. Should a reply broadcast to everyone (no player_index) also open/extend windows? Proposed: no.
3. Tell the player when the window closes ("(BuildBot stops listening)")? Proposed: only on end_conversation.

Decided (implemented): 1 restarts on each private reply; 2 no; 3 only on end_conversation.
An empty `players_online` (older mod) disables the leave check rather than ending every conversation.
