// Command factorio-mcp is an MCP server (stdio) that operates a Factorio game
// through the factorio_mcp mod over RCON.
//
// Environment:
//
//	FACTORIO_RCON_ADDR      host:port of the server's RCON interface
//	FACTORIO_RCON_PASSWORD  RCON password
//	FACTORIO_PLACE_ALLOW    comma-separated player names who may have the bot place
//	                        ghosts and talk to it in chat, in addition to in-game admins
//	FACTORIO_CHAT_ALLOW     comma-separated player names who may ask the bot questions in
//	                        chat but not have it place or deconstruct
//	FACTORIO_BOT_NAMES      comma-separated names the bot answers to, case-insensitive;
//	                        it speaks under the first (default BuildBot,bb).
//	                        FACTORIO_BOT_NAME (one name) is still read if this is unset.
//	FACTORIO_BOT_PERSONALITY       the bot's character, appended to its instructions (empty: built-in butler; "none": no personality)
//	FACTORIO_BOT_PERSONALITY_FILE  same, read from a file (wins over the variable)
//	FACTORIO_CHAT_MODE      "on" relays addressed chat as Claude Code channel events
//	FACTORIO_CHAT_POLL_MS   chat poll interval (default 1000)
//	FACTORIO_MEMORY         "on" lets the bot keep notes across sessions (default off;
//	                        needs FACTORIO_CHAT_MODE=on). Notes are per server, not per save.
//	FACTORIO_MEMORY_WRITERS         who may write player notes: admins|builders|talkers (default builders)
//	FACTORIO_MEMORY_SHARED_WRITERS  who may write shared notes: admins|builders|talkers (default admins)
//	FACTORIO_MEMORY_FILE            note file (default ~/factorio-memory.json)
//	FACTORIO_MEMORY_MAX_NOTES       note cap (default 500)
//	FACTORIO_FETCH_ALLOW    comma-separated domains (subdomains included) the bot may fetch
//	                        pages from with fetch_url; empty = no fetching (needs FACTORIO_CHAT_MODE=on)
//	FACTORIO_FETCH_MAX_BYTES  page size cap (default 1048576, minimum 1024)
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/adapter/rcon"
	"bentonroberts.com/factorio/mcp/internal/chat"
	"bentonroberts.com/factorio/mcp/internal/fetch"
	"bentonroberts.com/factorio/mcp/internal/library"
	"bentonroberts.com/factorio/mcp/internal/mcpserver"
	"bentonroberts.com/factorio/mcp/internal/memory"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	addr, pw := os.Getenv("FACTORIO_RCON_ADDR"), os.Getenv("FACTORIO_RCON_PASSWORD")
	if addr == "" || pw == "" {
		fmt.Fprintln(os.Stderr, "factorio-mcp: FACTORIO_RCON_ADDR and FACTORIO_RCON_PASSWORD must be set")
		os.Exit(2)
	}
	botNames := splitList(envOr("FACTORIO_BOT_NAMES", envOr("FACTORIO_BOT_NAME", "BuildBot,bb")))
	if len(botNames) == 0 {
		fmt.Fprintln(os.Stderr, "factorio-mcp: FACTORIO_BOT_NAMES is empty")
		os.Exit(2)
	}
	botName := botNames[0]
	personality := os.Getenv("FACTORIO_BOT_PERSONALITY")
	if f := os.Getenv("FACTORIO_BOT_PERSONALITY_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, "factorio-mcp:", err)
			os.Exit(2)
		}
		personality = string(b)
	}
	personality = mcpserver.ResolvePersonality(personality)
	allow := splitList(os.Getenv("FACTORIO_PLACE_ALLOW"))
	chatOn := os.Getenv("FACTORIO_CHAT_MODE") == "on"
	pollMS, err := strconv.Atoi(envOr("FACTORIO_CHAT_POLL_MS", "1000"))
	if err != nil || pollMS < 100 {
		fmt.Fprintln(os.Stderr, "factorio-mcp: FACTORIO_CHAT_POLL_MS must be a number >= 100")
		os.Exit(2)
	}
	convSec, err := strconv.Atoi(envOr("FACTORIO_CONVERSATION_SECONDS", "120"))
	if err != nil || convSec < 0 {
		fmt.Fprintln(os.Stderr, "factorio-mcp: FACTORIO_CONVERSATION_SECONDS must be a number >= 0")
		os.Exit(2)
	}
	var store *memory.Store
	var memWriters, memSharedWriters mcpserver.WritePolicy
	switch v := envOr("FACTORIO_MEMORY", "off"); v {
	case "off":
	case "on":
		if !chatOn {
			fatal("FACTORIO_MEMORY=on requires FACTORIO_CHAT_MODE=on")
		}
		memWriters, err = mcpserver.ParseWritePolicy(envOr("FACTORIO_MEMORY_WRITERS", "builders"))
		if err != nil {
			fatal("FACTORIO_MEMORY_WRITERS: " + err.Error())
		}
		memSharedWriters, err = mcpserver.ParseWritePolicy(envOr("FACTORIO_MEMORY_SHARED_WRITERS", "admins"))
		if err != nil {
			fatal("FACTORIO_MEMORY_SHARED_WRITERS: " + err.Error())
		}
		maxNotes, err := strconv.Atoi(envOr("FACTORIO_MEMORY_MAX_NOTES", "500"))
		if err != nil || maxNotes < 1 {
			fatal("FACTORIO_MEMORY_MAX_NOTES must be a number >= 1")
		}
		file := os.Getenv("FACTORIO_MEMORY_FILE")
		if file == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				fatal("FACTORIO_MEMORY_FILE is unset and the home directory is unknown: " + err.Error())
			}
			file = filepath.Join(home, "factorio-memory.json")
		}
		if store, err = memory.Open(file, maxNotes); err != nil {
			fatal("cannot open memory file: " + err.Error())
		}
	default:
		fatal(fmt.Sprintf("FACTORIO_MEMORY must be on or off, got %q", v))
	}

	var fetcher *fetch.Fetcher
	if domains := splitList(os.Getenv("FACTORIO_FETCH_ALLOW")); len(domains) > 0 {
		if !chatOn {
			fatal("FACTORIO_FETCH_ALLOW requires FACTORIO_CHAT_MODE=on")
		}
		maxBytes, err := strconv.ParseInt(envOr("FACTORIO_FETCH_MAX_BYTES", "1048576"), 10, 64)
		if err != nil || maxBytes < 1024 {
			fatal("FACTORIO_FETCH_MAX_BYTES must be a number >= 1024")
		}
		if fetcher, err = fetch.New(domains, maxBytes, nil); err != nil {
			fatal("FACTORIO_FETCH_ALLOW: " + err.Error())
		}
	}

	conn := rcon.Dial(addr, pw)
	defer conn.Close()
	game := rcon.NewGame(conn).WithPlaceAllow(allow).WithBotName(botName)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	transport := &mcpserver.ChannelTransport{Inner: &mcp.StdioTransport{}}
	opts := mcpserver.Options{Channel: chatOn, BotNames: botNames, Personality: personality}
	if chatOn {
		relay := chat.NewRelay(game, transport, chat.Config{
			BotNames: botNames, Allow: allow, AskOnly: splitList(os.Getenv("FACTORIO_CHAT_ALLOW")), Poll: time.Duration(pollMS) * time.Millisecond,
			ConvWindow: time.Duration(convSec) * time.Second,
		}, log)
		opts.MayAct = relay.MayAct
		if store != nil {
			opts.Memory, opts.MemoryWriters, opts.MemorySharedWriters, opts.Requester = store, memWriters, memSharedWriters, relay.Requester
		}
		if fetcher != nil {
			opts.Fetcher, opts.Requester = fetcher, relay.Requester
		}
		if convSec > 0 {
			opts.Conversations = relay
		}
		var once sync.Once
		opts.OnInitialized = func() { once.Do(func() { go relay.Run(ctx) }) }
	}
	if err := mcpserver.New(library.NewCache(game, 64), opts).Run(ctx, transport); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "factorio-mcp:", msg)
	os.Exit(2)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}
