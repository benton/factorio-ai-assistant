package exporter

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

// Source reads one statistics snapshot from the game.
type Source interface {
	Stats(ctx context.Context) (domain.Stats, error)
}

// Exporter polls a Source and serves the latest snapshot. Scrapes never call
// the Source.
type Exporter struct {
	src      Source
	interval time.Duration
	opts     Options
	log      *slog.Logger

	mu     sync.RWMutex
	snap   *domain.Stats
	health Health
	failed bool // last poll failed; logs only on change
}

func New(src Source, interval time.Duration, o Options, log *slog.Logger) *Exporter {
	return &Exporter{src: src, interval: interval, opts: o, log: log}
}

// Run polls at once and then every interval until ctx ends.
func (e *Exporter) Run(ctx context.Context) {
	t := time.NewTicker(e.interval)
	defer t.Stop()
	for {
		e.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (e *Exporter) poll(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, e.interval)
	defer cancel()
	start := time.Now()
	s, err := e.src.Stats(ctx)
	took := time.Since(start).Seconds()

	e.mu.Lock()
	defer e.mu.Unlock()
	e.health.PollSeconds = took
	if err != nil {
		e.health.Up = false
		e.health.Errors++
		if !e.failed {
			e.log.Warn("poll failed; serving the last snapshot", "err", err)
		}
		e.failed = true
		return
	}
	if e.failed {
		e.log.Info("poll recovered")
	}
	e.failed = false
	e.health.Up = true
	e.snap = &s
}

// Handler serves /metrics and /healthz (200 when the last poll succeeded).
func (e *Exporter) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		e.mu.RLock()
		var b bytes.Buffer
		err := Render(&b, e.snap, e.health, e.opts)
		e.mu.RUnlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Write(b.Bytes())
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		e.mu.RLock()
		up := e.health.Up
		e.mu.RUnlock()
		if !up {
			http.Error(w, "game not reachable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok\n"))
	})
	return mux
}
