# Deploying Factorio AI Assistant

For an always-on server. To try it on your own computer first, see
[Getting started](https://github.com/benton/factorio-ai-assistant/blob/main/docs/getting-started.md).
The commands below run in a clone of the repository or the release's source archive.

Three processes: the **Factorio server** (with the soft-mod in its save), the
**Claude Code session** (interactive, in tmux, in a container) and
**factorio-mcp**, which Claude Code starts as its stdio MCP server inside that
container. The bot container runs independently of the game: game restarts do
not restart the session, and factorio-mcp reconnects to RCON when the game is
back.

Requirements everywhere: Factorio 2.1 server, Go 1.26 (to build the tools), a
container runtime (Docker or Podman), a Claude account that can use Claude Code
channels (individual plans can; Team/Enterprise admins must enable them).

Status: Linux runs in production; macOS was rehearsed end to end with
Podman; Windows follows the same steps but is untested.

## Common steps

### 1. Inject the soft-mod into the save

Stop the server first (it saves on shutdown), back the save up, then:

```
go build -o fmcp-softmod ./cmd/fmcp-softmod      # or use the one from the release download
./fmcp-softmod inject <save>.zip -o /tmp/injected.zip && mv /tmp/injected.zip <save>.zip
```

Without `-o` it replaces the save and keeps `<save>.zip.bak` next to it; avoid
that in a saves folder the server scans. The injector refuses custom scenarios
that do not use `event_handler` (freeplay does). Re-injecting upgrades in
place; `fmcp-softmod remove` takes it out. Autosaves carry the soft-mod too.
Don't inject into a save that is played with the `factorio-ai-assistant` mod: the
two clash. Players with the old `factorio_mcp` development mod installed see a "Sync mods" dialog that
disables it; confirm.

### 2. Enable RCON on the server

Add `--rcon-bind 127.0.0.1:27015 --rcon-password <pw>` to the server command
line. Generate the password (`openssl rand -hex 16`) and keep it in a file
readable only by the server's user.

### 3. Build the bot image

From the repo root (the build compiles factorio-mcp from the vendored sources):

```
docker build -f deploy/claude/Containerfile -t factorio-claude .
# or, to a remote Docker host:  git archive HEAD | ssh host docker build -f deploy/claude/Containerfile -t factorio-claude -
```

### 4. Bot env file

Copy `deploy/claude/bot.env.example`, mode 600, and set at least
`FACTORIO_RCON_PASSWORD`. See [configuration](configuration.md).

### 5. First start: log in

```
docker exec -it factorio-claude tmux attach -t bot
```

Pick a theme, `/login` (opens a URL to authorize), accept folder trust, the
`factorio` MCP server and the development-channels warning, then detach with
**Ctrl-b d** (not `/exit`, which ends the session and stops the container).
The login persists in the state volume. Every later start of the container
shows the development-channels warning again; the entrypoint confirms it
unattended (`BOT_CONFIRM_CHANNELS`, default 1; 0 disables). It polls the tmux
pane for up to 60 s and sends Enter once, only when the pane shows both
"WARNING: Loading development channels" and "Channels: server:factorio" with
"1. I am using this for local development" highlighted. That is safe because
the only channel loaded is this image's own factorio-mcp server, and exact
matching means a changed prompt is never blindly accepted. If the text never
appears or differs, nothing is sent and the container log says someone must
attach and confirm.

With `FACTORIO_MEMORY=on`, the bot's notes file (`factorio-memory.json`) lives in the same persisted `/home/bot` mount.

If `factorio-mcp` fails at startup (a corrupt or hand-edited memory file with duplicate ids or an unknown scope,
a bad variable such as `FACTORIO_MEMORY=on` without chat mode), Claude Code starts without the Factorio
tools and the bot cannot act. Check the Claude Code MCP logs (`/mcp` in the session, or `claude --debug`), or run
`factorio-mcp` by hand inside the container with the same env: it prints the reason and exits. For a bad
notes file, stop the bot (`systemctl stop factorio-claude`), fix the JSON (or move it aside to start with no notes),
and start it again.

### 6. Test

Join with a vanilla client, as an admin: `BuildBot, how is my power?`.

## Linux (systemd + Docker)

Paths are examples.

```
mkdir -p /srv/factorio-claude/home && chown 10001:10001 /srv/factorio-claude/home && chmod 700 /srv/factorio-claude/home
install -m 600 bot.env /srv/factorio-claude/bot.env
cp deploy/systemd/factorio-claude.service /etc/systemd/system/   # adjust the paths inside
systemctl daemon-reload && systemctl enable --now factorio-claude
```

The state directory must be owned by uid 10001 (the image's `bot` user), or
`/login` fails with "credentials could not be saved". The unit runs the
container with `--net host`, so `127.0.0.1:27015` reaches a server on the same
host. If the game server is itself a container, give it `--net host` too, or
point `FACTORIO_RCON_ADDR` at its address.

For the server, add the RCON flags to its start script, e.g. reading the
password from a file:

```
[ -f /data/config/rcon-password ] && \
  CONFIG_ARGS="$CONFIG_ARGS --rcon-bind 127.0.0.1:27015 --rcon-password $(cat /data/config/rcon-password)"
```

Operations:

- attach: `docker exec -it factorio-claude tmux attach -t bot`
- restart the bot (new config, new image): `systemctl restart factorio-claude`, the entrypoint confirms the channels prompt itself (attach only if its log says it could not)
- logs: `journalctl -u factorio-claude`; factorio-mcp logs to the session's MCP log (`/mcp` in the session)
- upgrade the soft-mod: stop the game, back up, inject the new `fmcp-softmod`, start
- rollback: restore the backed-up save (or `fmcp-softmod remove`); `systemctl disable --now factorio-claude`

## macOS (Podman or Docker Desktop)

Run the dedicated server from the Steam build:

```
F="$HOME/Library/Application Support/Steam/steamapps/common/Factorio/factorio.app/Contents/MacOS/factorio"
"$F" --start-server "$HOME/Library/Application Support/factorio/saves/<save>.zip" \
  --rcon-bind 127.0.0.1:27015 --rcon-password "$(cat ~/.factorio-rcon-password)"
```

(`scripts/devserver.sh` does this for development, with its own config dir.)

Containers on macOS run in a Linux VM, so `--net host` does not reach the Mac.
Point the bot at the host alias instead, and use a named volume for its state
(a bind-mounted Mac folder shows the wrong owner inside the VM and `/login`
fails):

```
podman machine start
podman volume create factorio-claude-home
podman run -d --name factorio-claude --restart unless-stopped \
  --env-file bot.env -e FACTORIO_RCON_ADDR=host.containers.internal:27015 \
  -v factorio-claude-home:/home/bot factorio-claude
podman exec -it factorio-claude tmux attach -t bot
```

With Docker Desktop use `host.docker.internal` instead. Both forward to the
Mac's loopback, so RCON can stay on 127.0.0.1.

## Windows (Docker Desktop, untested)

Run the dedicated server (Steam build shown):

```
"C:\Program Files (x86)\Steam\steamapps\common\Factorio\bin\x64\factorio.exe" ^
  --start-server "%APPDATA%\Factorio\saves\<save>.zip" ^
  --rcon-bind 127.0.0.1:27015 --rcon-password <pw>
```

Build `fmcp-softmod.exe` with `go build ./cmd/fmcp-softmod` and inject as in
step 1 (saves live in `%APPDATA%\Factorio\saves`). Docker Desktop (WSL 2
backend) runs the bot like macOS:

```
docker volume create factorio-claude-home
docker run -d --name factorio-claude --restart unless-stopped ^
  --env-file bot.env -e FACTORIO_RCON_ADDR=host.docker.internal:27015 ^
  -v factorio-claude-home:/home/bot factorio-claude
docker exec -it factorio-claude tmux attach -t bot
```

If the container cannot reach RCON on 127.0.0.1, bind RCON to the host's
vEthernet (WSL) address instead and allow TCP 27015 from that network only in
Windows Defender Firewall. To start everything at logon, use Task Scheduler for
the server; Docker's `--restart unless-stopped` covers the bot.

## Stats exporter (Prometheus + Grafana)

`fmcp-exporter` (in the bot image) polls the soft-mod's `get_stats` every 15 s and
serves the numbers behind the in-game statistics panels on
`http://127.0.0.1:9840/metrics`. It needs a save whose soft-mod has `get_stats`:
until the next release re-injects it, `factorio_up` stays 0. Settings are in
[configuration](configuration.md#fmcp-exporter-prometheus-metrics).

On Linux, install the unit next to the bot's:

```sh
sudo cp deploy/systemd/factorio-exporter.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now factorio-exporter
curl -s 127.0.0.1:9840/metrics | grep factorio_up
```

Add the scrape target to the Prometheus on the same host:

```yaml
scrape_configs:
  - job_name: factorio
    scrape_interval: 15s
    static_configs:
      - targets: ["127.0.0.1:9840"]
```

Import `deploy/grafana/factorio.json` in Grafana (Dashboards → New → Import) and
pick the Prometheus data source, or drop it into a provisioned dashboards folder.

The exporter reports game time, not wall time: a paused game shows flat
counters, and loading an older save looks like a counter reset, which `rate()`
handles.

## Releases through GitLab CI

`.gitlab-ci.yml`:

- **test** (merge requests, the default branch, tags): `gofmt`, `go vet`
  (including the integration package), `go test ./...`, which covers the unit
  tests and both contract suites (Go adapter and the mod's Lua). The podman
  integration suite stays local.
- **build** (`v*` tags): builds `deploy/claude/Containerfile` and pushes
  `$CI_REGISTRY_IMAGE:<tag>`, `:<sha>` and `:latest`.
- **deploy** (`v*` tags, manual, only when `DEPLOY_HOST` is set): SSH to
  `$DEPLOY_USER@$DEPLOY_HOST:$DEPLOY_PORT` with the protected `DEPLOY_KEY`; the
  key is bound to the forced command `sudo /usr/local/bin/factorio-ai-bot-release <tag>`
  (`deploy/release/`).

CI variables: `DEPLOY_HOST`, `DEPLOY_PORT` (default 22), `DEPLOY_USER`,
`DEPLOY_KNOWN_HOSTS` (the host's line from `ssh-keyscan -p <port> <host>`, so
the runner pins the host key) and `DEPLOY_KEY` (private key, protected).
Protect `v*` tags so only maintainers can release.

The release script tags the new image `factorio-claude:latest`, then (after any
game restart, at the end) runs `systemctl restart factorio-claude` and waits up
to ~2 minutes for the bot: container running, a factorio-mcp process inside,
and the channels prompt gone. Not ready in time prints a warning with the attach
command but does not fail the release; a container that is not running does
fail it. It restarts the game only if `fmcp-softmod check` finds the newest save's
soft-mod out of date; then it warns online players, waits 30 s, stops the game,
backs the save up to `<TEMP>/<save>-pre-<tag>-<time>.zip`, injects, starts,
and waits for `poll_chat` to answer. Keep new Lua compatible with the previous
Go server anyway, since the game can briefly run ahead of the bot.

Release: `git tag v0.2.0 && git push origin v0.2.0`, then play the deploy job.

Host setup (once, as root):

```
cat > /etc/default/factorio-ai-bot-release <<'CONF'
IMAGE_REPO=registry.example.com/you/factorio-ai-bot   # required; root must be able to pull it
SAVES=/srv/factorio/saves                             # defaults shown
TEMP=/srv/factorio/temp
GAME_LOG=/srv/factorio/factorio-current.log
GAME_UNIT=factorio
BOTENV=/srv/factorio-claude/bot.env
CONF
useradd -r -m -s /bin/sh factorio-ai-bot-deploy
install -d -m 700 -o factorio-ai-bot-deploy ~factorio-ai-bot-deploy/.ssh
echo 'command="sudo /usr/local/bin/factorio-ai-bot-release \"$SSH_ORIGINAL_COMMAND\"",restrict ssh-ed25519 AAAA... factorio-ai-bot-ci' \
  > ~factorio-ai-bot-deploy/.ssh/authorized_keys
install -m 755 deploy/release/factorio-ai-bot-release /usr/local/bin/
install -m 440 deploy/release/sudoers-factorio-ai-bot-deploy /etc/sudoers.d/factorio-ai-bot-deploy && visudo -c
install -m 644 deploy/release/60-factorio-ai-bot-deploy.conf /etc/ssh/sshd_config.d/ && sshd -t && systemctl reload ssh
```
