// Command fmcp-exporter polls the factorio_mcp soft-mod's get_stats over RCON
// and serves the latest snapshot as Prometheus metrics on /metrics (and
// /healthz). Scrapes never touch RCON.
//
// Environment:
//
//	FACTORIO_RCON_ADDR      host:port of the server's RCON interface
//	FACTORIO_RCON_PASSWORD  RCON password
//	FMCP_EXPORT_ADDR        listen address (default 127.0.0.1:9840)
//	FMCP_EXPORT_INTERVAL    poll interval, a Go duration of at least 1s (default 15s)
//	FMCP_EXPORT_PLATFORMS   space platforms: each, grouped (default) or off
//	FMCP_EXPORT_ITEMS       comma-separated item allowlist (default: every item)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"bentonroberts.com/factorio/mcp/internal/adapter/rcon"
	"bentonroberts.com/factorio/mcp/internal/exporter"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	addr, pw := os.Getenv("FACTORIO_RCON_ADDR"), os.Getenv("FACTORIO_RCON_PASSWORD")
	if addr == "" || pw == "" {
		fail("FACTORIO_RCON_ADDR and FACTORIO_RCON_PASSWORD must be set")
	}
	interval, err := time.ParseDuration(envOr("FMCP_EXPORT_INTERVAL", "15s"))
	if err != nil || interval < time.Second {
		fail("FMCP_EXPORT_INTERVAL must be a duration of at least 1s")
	}
	opts := exporter.Options{Platforms: envOr("FMCP_EXPORT_PLATFORMS", "grouped")}
	switch opts.Platforms {
	case "each", "grouped", "off":
	default:
		fail("FMCP_EXPORT_PLATFORMS must be each, grouped or off")
	}
	if items := splitList(os.Getenv("FMCP_EXPORT_ITEMS")); len(items) > 0 {
		opts.Items = map[string]bool{}
		for _, i := range items {
			opts.Items[i] = true
		}
	}
	listen := envOr("FMCP_EXPORT_ADDR", "127.0.0.1:9840")

	conn := rcon.Dial(addr, pw)
	defer conn.Close()
	e := exporter.New(rcon.NewGame(conn), interval, opts, log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go e.Run(ctx)

	srv := &http.Server{Addr: listen, Handler: e.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	log.Info("serving metrics", "addr", listen, "interval", interval, "platforms", opts.Platforms)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "fmcp-exporter:", msg)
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
