# Getting started

This gets you from nothing to asking `BuildBot, how is my power?` in game chat.

You need three things, all on the computer that hosts the game:

| Part | What it does | Where it comes from |
|---|---|---|
| The mod | lets the bot see and act in the game | the in-game mod browser, or your save (step 1) |
| `factorio-mcp` | connects the game to Claude | the [release download](https://github.com/benton/factorio-ai-assistant/releases) for your system |
| [Claude Code](https://code.claude.com/docs) | the AI itself | Anthropic; needs a Claude account that can use channels (Team and Enterprise admins must enable them) |

Good to know first:

- **Achievements are turned off** in a save the bot connects to: it uses Lua
  console commands. Try it on a copy of your save.
- **Factorio 2.1** is required, and the game must be **multiplayer**: a dedicated
  server, or one you host from the menu, even if you play alone.
- Lines addressed to the bot, and the game data it reads to answer, go to
  Anthropic under your account and count towards your plan's usage.

Download the archive for your system from the releases page and unpack it.

**On macOS, do this before the first start.** The programs are not notarized, so
macOS blocks them and the bot starts without its Factorio tools. Allow them with:

```
xattr -dr com.apple.quarantine <the unpacked folder>
```

## 1. Add the game side

Pick **one**. With both, the game fails to load the save.

**As a mod (simplest).** In Factorio, open *Mods*, search for *Factorio AI
Builder*, install it and restart. Everyone who joins needs it too; the game
offers to sync it for them. On a dedicated server, put
`factorio-ai-assistant_<version>.zip` in its `mods` folder.

**Inside the save (players need no mod).** Stop the game, back up the save, then:

```
./fmcp-softmod inject mysave.zip -o mysave-ai.zip
```

Load `mysave-ai.zip`. This works with freeplay and other scenarios that use the
standard event handler. `fmcp-softmod remove` takes it out again.

## 2. Turn on RCON

RCON is how `factorio-mcp` reaches the game. Anyone with the password controls
your server, so choose a long one and keep it on `127.0.0.1` (this computer only).

**Hosting from the menu:** quit Factorio, open `config/config.ini` in your
[user data folder](https://wiki.factorio.com/Application_directory), find these
two lines, remove the leading `;` and fill them in:

```
local-rcon-socket=127.0.0.1:27015
local-rcon-password=<a long password>
```

Then start your save with *Multiplayer → Host saved game*.

**Dedicated server:** add
`--rcon-bind 127.0.0.1:27015 --rcon-password <a long password>` to its command line.

## 3. Start the bot

### macOS and Linux

Install Claude Code and sign in once by running `claude`. Then, in the unpacked folder:

```
cp bot/bot.env.example bot/bot.env
chmod 600 bot/bot.env          # then set FACTORIO_RCON_PASSWORD in it
./start-bot.sh
```

Claude Code asks whether you trust the folder (choose *Yes*; the default is *No*)
and warns about development channels (a preview feature; the only one loaded is
this program). The bot gets the Factorio tools and nothing else on your computer. Leave
the terminal open: the bot runs as long as it does.

### Windows

Use the container in the [deployment guide](https://github.com/benton/factorio-ai-assistant/blob/main/docs/deployment.md#windows-docker-desktop-untested).
It has not been tested on Windows yet; reports are welcome.

### An always-on server

The [deployment guide](https://github.com/benton/factorio-ai-assistant/blob/main/docs/deployment.md)
runs the bot in a container that restarts with the machine.

## 4. Say hello

The first time the bot connects to a save, the game shows a Lua command and says
"Using Lua console commands will disable achievements. Please repeat the command
to proceed." You don't need to do anything: the bot confirms it.

Join the game as an admin and type:

```
BuildBot, how is my power?
```

The bot answers in chat. For the next two minutes you can keep talking without
its name. By default only admins may talk to it. To let others in, choose its
name, or change its personality (it is a Victorian butler until told otherwise),
see the [configuration guide](https://github.com/benton/factorio-ai-assistant/blob/main/docs/configuration.md).

## Use the tools without the chat bot

You can also use the game tools from your own Claude Code session, on any system
including Windows:

```
claude mcp add factorio -e FACTORIO_RCON_ADDR=127.0.0.1:27015 -e FACTORIO_RCON_PASSWORD=<password> -- /full/path/to/factorio-mcp
```

Then ask Claude about your factory while you are connected to the game.

## If it doesn't work

| What you see | Likely cause |
|---|---|
| No reply in chat | You are not an admin, or the line does not start with the bot's name. In the bot's terminal, `/mcp` shows whether `factorio` is connected |
| `factorio` failed to start | On macOS, the `xattr` step above was skipped. Otherwise `FACTORIO_RCON_PASSWORD` is missing or a setting is invalid. Run `factorio-mcp` by hand: it prints the reason |
| "factorio_mcp mod is not loaded" | Step 1 is missing in the save that is running |
| "mod speaks v…, server v…" | The mod and the download are from different releases; update both |
| The game reports a duplicate `factorio_mcp` interface | The save has the injected code and the mod is enabled too, or another mod uses that name. Keep one |
| Connection refused | RCON is off, on another port, or the game is not in multiplayer |

Something else? [Open an issue](https://github.com/benton/factorio-ai-assistant/issues).
