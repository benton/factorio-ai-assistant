package exporter

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

type fakeSource struct {
	mu    sync.Mutex
	errs  []error // consumed one per call; nil entries succeed
	calls int
}

func (f *fakeSource) Stats(context.Context) (domain.Stats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	var err error
	if len(f.errs) > 0 {
		err, f.errs = f.errs[0], f.errs[1:]
	}
	if err != nil {
		return domain.Stats{}, err
	}
	return *sample(), nil
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	b, _ := io.ReadAll(rec.Body)
	return rec.Code, string(b)
}

func newTest(src Source, log *slog.Logger) *Exporter {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return New(src, time.Second, Options{Platforms: "grouped"}, log)
}

var errDown = errors.New("connection refused")

func TestPollErrorKeepsSnapshot(t *testing.T) {
	e := newTest(&fakeSource{errs: []error{nil, errDown}}, nil)
	e.poll(context.Background())
	e.poll(context.Background())
	_, body := get(t, e.Handler(), "/metrics")
	for _, want := range []string{"factorio_up 0\n", "factorio_poll_errors_total 1\n", "factorio_game_tick 3600\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in\n%s", want, body)
		}
	}
	if code, _ := get(t, e.Handler(), "/healthz"); code != http.StatusServiceUnavailable {
		t.Errorf("healthz = %d, want 503", code)
	}
}

func TestRecovers(t *testing.T) {
	e := newTest(&fakeSource{errs: []error{errDown, nil}}, nil)
	e.poll(context.Background())
	if _, body := get(t, e.Handler(), "/metrics"); strings.Contains(body, "factorio_game_tick") {
		t.Errorf("snapshot before first good poll:\n%s", body)
	}
	e.poll(context.Background())
	_, body := get(t, e.Handler(), "/metrics")
	if !strings.Contains(body, "factorio_up 1\n") {
		t.Errorf("not up after recovery:\n%s", body)
	}
	if code, _ := get(t, e.Handler(), "/healthz"); code != http.StatusOK {
		t.Errorf("healthz = %d, want 200", code)
	}
}

func TestLogsOnStateChangeOnly(t *testing.T) {
	var buf bytes.Buffer
	e := newTest(&fakeSource{errs: []error{errDown, errDown, errDown, nil}}, slog.New(slog.NewTextHandler(&buf, nil)))
	for range 4 {
		e.poll(context.Background())
	}
	if n := strings.Count(buf.String(), "poll failed"); n != 1 {
		t.Errorf("logged %d failures, want 1:\n%s", n, buf.String())
	}
	if n := strings.Count(buf.String(), "poll recovered"); n != 1 {
		t.Errorf("logged %d recoveries, want 1:\n%s", n, buf.String())
	}
}

func TestScrapeDoesNotPoll(t *testing.T) {
	src := &fakeSource{}
	e := newTest(src, nil)
	e.poll(context.Background())
	for range 10 {
		get(t, e.Handler(), "/metrics")
	}
	if src.calls != 1 {
		t.Errorf("source called %d times, want 1", src.calls)
	}
}

func TestConcurrentScrape(t *testing.T) {
	e := newTest(&fakeSource{}, nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() { defer wg.Done(); e.poll(context.Background()) }()
		go func() {
			defer wg.Done()
			if code, _ := get(t, e.Handler(), "/metrics"); code != http.StatusOK {
				t.Errorf("metrics = %d", code)
			}
		}()
	}
	wg.Wait()
}

func TestRunPollsImmediatelyAndStops(t *testing.T) {
	src := &fakeSource{}
	e := New(src, time.Hour, Options{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		src.mu.Lock()
		n := src.calls
		src.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if src.calls != 1 {
		t.Errorf("calls = %d, want 1", src.calls)
	}
}
