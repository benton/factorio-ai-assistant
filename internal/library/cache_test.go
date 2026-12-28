package library

import (
	"context"
	"testing"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

type fakePort struct {
	domain.GamePort
	sums     map[domain.LibraryPath]string
	gotKnown []map[domain.LibraryPath]string
}

func (f *fakePort) InspectBlueprints(_ context.Context, q domain.InspectQuery) (domain.InspectResult, error) {
	k := map[domain.LibraryPath]string{}
	for p, c := range q.Known {
		k[p] = c
	}
	f.gotKnown = append(f.gotKnown, k)
	var out []domain.BlueprintInspection
	for _, p := range q.Paths {
		sum := f.sums[p]
		if q.Known[p] == sum {
			out = append(out, domain.BlueprintInspection{Path: p, Checksum: sum, Unchanged: true}) // mod sends no Names
			continue
		}
		out = append(out, domain.BlueprintInspection{Path: p, Names: []string{"n" + string(p)}, Checksum: sum,
			Summary: &domain.BlueprintSummary{EntityCounts: map[string]int{"x": 1}}})
	}
	return domain.InspectResult{Results: out}, nil
}

func newFake() *fakePort {
	return &fakePort{sums: map[domain.LibraryPath]string{"1": "aaaa0001", "2": "aaaa0002", "3": "aaaa0003"}}
}

func TestCacheServesUnchangedFromMemory(t *testing.T) {
	f := newFake()
	c := NewCache(f, 8)
	q := domain.InspectQuery{Paths: []domain.LibraryPath{"1"}}
	_, _ = c.InspectBlueprints(context.Background(), q)
	second, _ := c.InspectBlueprints(context.Background(), q)
	if f.gotKnown[1]["1"] != "aaaa0001" {
		t.Fatalf("known not sent: %v", f.gotKnown[1])
	}
	if second.Results[0].Unchanged || second.Results[0].Summary == nil || len(second.Results[0].Names) != 1 || second.Results[0].Names[0] != "n1" || second.Results[0].Path != "1" {
		t.Fatalf("not served from cache: %+v", second.Results[0])
	}
}

func TestCacheRespectsCallerKnown(t *testing.T) {
	f := newFake()
	c := NewCache(f, 8)
	q := domain.InspectQuery{Paths: []domain.LibraryPath{"1"}}
	c.InspectBlueprints(context.Background(), q)
	q.Known = map[domain.LibraryPath]string{"1": "aaaa0001"}
	res, _ := c.InspectBlueprints(context.Background(), q)
	if !res.Results[0].Unchanged || res.Results[0].Summary != nil {
		t.Fatalf("expected minimal unchanged: %+v", res.Results[0])
	}
}

func TestCacheKeysByDetailAndPage(t *testing.T) {
	f := newFake()
	c := NewCache(f, 8)
	c.InspectBlueprints(context.Background(), domain.InspectQuery{Paths: []domain.LibraryPath{"1"}})
	c.InspectBlueprints(context.Background(), domain.InspectQuery{Paths: []domain.LibraryPath{"1"}, Detail: "full"})
	if _, ok := f.gotKnown[1]["1"]; ok {
		t.Fatalf("summary cache leaked to full: %v", f.gotKnown[1])
	}
	c.InspectBlueprints(context.Background(), domain.InspectQuery{Paths: []domain.LibraryPath{"1"}, Detail: "full", Offset: 5})
	if _, ok := f.gotKnown[2]["1"]; ok {
		t.Fatalf("page 0 leaked to offset 5: %v", f.gotKnown[2])
	}
}

func TestCacheEvictsOldest(t *testing.T) {
	f := newFake()
	c := NewCache(f, 2)
	for _, p := range []domain.LibraryPath{"1", "2", "3"} {
		c.InspectBlueprints(context.Background(), domain.InspectQuery{Paths: []domain.LibraryPath{p}})
	}
	c.InspectBlueprints(context.Background(), domain.InspectQuery{Paths: []domain.LibraryPath{"1"}})
	k := f.gotKnown[3]
	if _, ok := k["1"]; ok {
		t.Fatalf("evicted entry still known: %v", k)
	}
	if k["3"] != "aaaa0003" {
		t.Fatalf("recent entry missing: %v", k)
	}
}

func TestCacheSkipsErrors(t *testing.T) {
	c := NewCache(&errPort{}, 2)
	q := domain.InspectQuery{Paths: []domain.LibraryPath{"1"}}
	c.InspectBlueprints(context.Background(), q)
	if len(c.entries) != 0 {
		t.Fatal("error result cached")
	}
}

type errPort struct{ domain.GamePort }

func (errPort) InspectBlueprints(_ context.Context, q domain.InspectQuery) (domain.InspectResult, error) {
	return domain.InspectResult{Results: []domain.BlueprintInspection{{Path: "1", Checksum: "x", Error: &domain.ItemError{}}}}, nil
}

func TestCacheInBatchEvictionStillServed(t *testing.T) {
	f := newFake()
	c := NewCache(f, 2)
	ctx := context.Background()
	c.InspectBlueprints(ctx, domain.InspectQuery{Paths: []domain.LibraryPath{"1"}})
	c.InspectBlueprints(ctx, domain.InspectQuery{Paths: []domain.LibraryPath{"2"}})
	// 3 is fresh and stored first, evicting 1 before its unchanged answer is processed.
	res, _ := c.InspectBlueprints(ctx, domain.InspectQuery{Paths: []domain.LibraryPath{"3", "1", "2"}})
	for _, r := range res.Results {
		if r.Unchanged || r.Summary == nil || len(r.Names) != 1 {
			t.Fatalf("spurious unchanged: %+v", r)
		}
	}
}

func TestCacheReturnsCopies(t *testing.T) {
	c := NewCache(newFake(), 4)
	ctx := context.Background()
	q := domain.InspectQuery{Paths: []domain.LibraryPath{"1"}}
	first, _ := c.InspectBlueprints(ctx, q)
	first.Results[0].Summary.EntityCounts["x"] = 99
	first.Results[0].Names[0] = "mutated"
	second, _ := c.InspectBlueprints(ctx, q)
	if second.Results[0].Summary.EntityCounts["x"] != 1 || second.Results[0].Names[0] != "n1" {
		t.Fatalf("cache mutated via caller: %+v", second.Results[0])
	}
}

func TestCacheEvictionPrunesLatest(t *testing.T) {
	c := NewCache(newFake(), 1)
	for _, p := range []domain.LibraryPath{"1", "2", "3"} {
		c.InspectBlueprints(context.Background(), domain.InspectQuery{Paths: []domain.LibraryPath{p}})
	}
	if len(c.latest) != 1 {
		t.Fatalf("latest not pruned: %v", c.latest)
	}
}

// A caller's known checksum means it holds the summary, so it must not turn a full request into "unchanged".
func TestCacheIgnoresCallerKnownForFull(t *testing.T) {
	f := newFake()
	c := NewCache(f, 8)
	ctx := context.Background()
	full := domain.InspectQuery{Paths: []domain.LibraryPath{"1"}, Detail: "full", Known: map[domain.LibraryPath]string{"1": "aaaa0001"}}
	res, _ := c.InspectBlueprints(ctx, full)
	if _, ok := f.gotKnown[0]["1"]; ok {
		t.Fatalf("caller known forwarded for full: %v", f.gotKnown[0])
	}
	if res.Results[0].Unchanged || res.Results[0].Summary == nil {
		t.Fatalf("full after summary came back minimal: %+v", res.Results[0])
	}
	// Once the cache holds the full result it answers from memory, still not minimal.
	res, _ = c.InspectBlueprints(ctx, full)
	if f.gotKnown[1]["1"] != "aaaa0001" || res.Results[0].Unchanged || res.Results[0].Summary == nil {
		t.Fatalf("cached full not served: known=%v res=%+v", f.gotKnown[1], res.Results[0])
	}
}

func TestCacheSummaryIgnoresPaging(t *testing.T) {
	f := newFake()
	c := NewCache(f, 8)
	ctx := context.Background()
	c.InspectBlueprints(ctx, domain.InspectQuery{Paths: []domain.LibraryPath{"1"}, Offset: 5, Limit: 10})
	c.InspectBlueprints(ctx, domain.InspectQuery{Paths: []domain.LibraryPath{"1"}})
	if f.gotKnown[1]["1"] != "aaaa0001" {
		t.Fatalf("summary keyed by page: %v", f.gotKnown[1])
	}
}
