# Factorio AI Assistant

**Brings yet another level of automation to the world's greatest automation game.**

Talk to an AI building assistant in game chat:

> **You:** BuildBot, why is my nuclear plant not producing?
>
> **You:** bb: design me a 12-furnace smelting column

It looks at your live factory, answers in chat, and designs blueprints. It can
put a blueprint in your cursor or, once you agree, place it as ghosts for your
construction bots.

**It does not play the game for you.** It helps you understand the factory you
have and improve it yourself. Until you have construction bots, it is mostly a
way to learn the depth of the game; once you do, it becomes a design assistant too.

## This mod is one of three parts

The mod does nothing visible by itself. You also need:

1. **The companion program**, `factorio-mcp`, free and open source, for
   Windows, macOS and Linux:
   [download](https://github.com/benton/factorio-ai-assistant/releases).
2. **Claude Code**, signed in to a Claude account that can use channels.
   Claude is a separate paid service, and the bot uses your plan's allowance.

They run outside the game, on the computer hosting it. Follow the
[setup guide](https://github.com/benton/factorio-ai-assistant/blob/main/docs/getting-started.md).

## What it can do

- **Diagnose:** power, production, stuck trains, idle machines, circuit networks.
- **Design:** new blueprints, or changed copies of ones from the shared Game
  blueprints library.
- **Build:** ghosts and deconstruction orders for your own bots, only after you
  confirm. It never edits your existing machines.
- **Behave:** it sees only your force and the chunks you have charted. Admins
  decide who may talk to it and who may have it build.

## Before you install

- **Achievements are turned off** in any save it connects to, because it uses
  Lua console commands.
- **It needs a multiplayer game**, dedicated or hosted from the menu. A plain
  single-player game has no RCON; host one and play it alone.
- **Everyone on the server needs the mod.** To spare your players that, the
  download can put the same code inside your save instead. Use one or the
  other, never both.
- **Chat goes to an AI service.** Lines addressed to the bot, and the factory
  data it reads to answer, are sent to Anthropic under your account.

This is an unofficial fan project, not affiliated with Wube Software or Anthropic.
MIT licence.
