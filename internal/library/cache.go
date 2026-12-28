// Package library holds decorators around the game blueprint library port.
package library

import (
	"container/list"
	"context"
	"fmt"
	"sync"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

const (
	defaultDetail = "summary"
	defaultLimit  = 200
)

// Cache decorates a GamePort, remembering blueprint inspections by checksum so
// repeat inspections send no large payloads over RCON.
type Cache struct {
	domain.GamePort
	mu      sync.Mutex
	size    int
	order   *list.List // front = most recent
	entries map[string]*list.Element
	latest  map[domain.LibraryPath]string // path -> checksum of newest stored result
}

type entry struct {
	key  string
	path domain.LibraryPath
	sum  string
	val  domain.BlueprintInspection
}

// NewCache wraps g, keeping at most size inspections (LRU).
func NewCache(g domain.GamePort, size int) *Cache {
	if size < 1 {
		size = 1
	}
	return &Cache{GamePort: g, size: size, order: list.New(),
		entries: map[string]*list.Element{}, latest: map[domain.LibraryPath]string{}}
}

// cacheKey names one stored inspection. A summary does not depend on the page.
func cacheKey(checksum, detail string, offset, limit int) string {
	if detail == defaultDetail {
		offset, limit = 0, 0
	}
	return fmt.Sprintf("%s|%s|%d|%d", checksum, detail, offset, limit)
}

// InspectBlueprints tells the port which checksums are already cached, then
// swaps its "unchanged" answers for the cached inspections. A caller's Known
// means it holds that blueprint's summary, so it applies to summary requests
// only; for "full" the caller still gets the entities (from cache or the port).
func (c *Cache) InspectBlueprints(ctx context.Context, q domain.InspectQuery) (domain.InspectResult, error) {
	detail := string(q.Detail)
	if detail == "" {
		detail = defaultDetail
	}
	limit := q.Limit
	if limit == 0 {
		limit = defaultLimit
	}

	var callerKnown map[domain.LibraryPath]string
	if detail == defaultDetail {
		callerKnown = q.Known
	}
	known := make(map[domain.LibraryPath]string, len(callerKnown))
	// snapshot holds private copies so later eviction cannot lose an entry we told the port about.
	snapshot := map[domain.LibraryPath]domain.BlueprintInspection{}
	c.mu.Lock()
	for p, sum := range c.latest {
		if el, ok := c.entries[cacheKey(sum, detail, q.Offset, limit)]; ok {
			known[p] = sum
			snapshot[p] = clone(el.Value.(*entry).val)
		}
	}
	c.mu.Unlock()
	for p, sum := range callerKnown {
		known[p] = sum
	}
	q.Known = known

	out, err := c.GamePort.InspectBlueprints(ctx, q)
	if err != nil {
		return out, err
	}
	res := out.Results

	c.mu.Lock()
	defer c.mu.Unlock()
	var missing []int
	for i, r := range res {
		if r.Error != nil || r.Checksum == "" {
			continue
		}
		key := cacheKey(r.Checksum, detail, q.Offset, limit)
		if !r.Unchanged {
			c.store(key, r)
			c.latest[r.Path] = r.Checksum
			res[i] = clone(r)
			continue
		}
		if callerKnown[r.Path] == r.Checksum {
			continue
		}
		if cached, ok := snapshot[r.Path]; ok && cached.Checksum == r.Checksum {
			cached.Path = r.Path
			if len(r.Names) > 0 {
				cached.Names = append([]string(nil), r.Names...)
			}
			res[i] = cached
			if el, ok := c.entries[key]; ok { // only an inspection actually served counts as recent use
				c.order.MoveToFront(el)
			}
			continue
		}
		missing = append(missing, i)
	}
	if len(missing) > 0 {
		// The port answered "unchanged" for something we cannot supply: refetch without Known.
		paths := make([]domain.LibraryPath, len(missing))
		for j, i := range missing {
			paths[j] = res[i].Path
		}
		retry := q
		retry.Paths, retry.Known = paths, nil
		c.mu.Unlock()
		fresh, err := c.GamePort.InspectBlueprints(ctx, retry)
		c.mu.Lock()
		if err != nil {
			return domain.InspectResult{}, err
		}
		for _, r := range fresh.Results {
			if r.Error == nil && r.Checksum != "" && !r.Unchanged {
				c.store(cacheKey(r.Checksum, detail, q.Offset, limit), r)
				c.latest[r.Path] = r.Checksum
			}
		}
		byPath := map[domain.LibraryPath]domain.BlueprintInspection{}
		for _, r := range fresh.Results {
			byPath[r.Path] = r
		}
		for _, i := range missing {
			if r, ok := byPath[res[i].Path]; ok {
				res[i] = clone(r)
			}
		}
	}
	return domain.InspectResult{Results: res, Truncated: out.Truncated}, nil
}

func (c *Cache) store(key string, r domain.BlueprintInspection) {
	if el, ok := c.entries[key]; ok {
		el.Value.(*entry).val = clone(r)
		c.order.MoveToFront(el)
		return
	}
	c.entries[key] = c.order.PushFront(&entry{key: key, path: r.Path, sum: r.Checksum, val: clone(r)})
	for c.order.Len() > c.size {
		old := c.order.Back()
		c.order.Remove(old)
		e := old.Value.(*entry)
		delete(c.entries, e.key)
		if c.latest[e.path] == e.sum {
			delete(c.latest, e.path)
		}
	}
}

// clone copies the mutable parts of an inspection so callers and the cache never share them.
func clone(r domain.BlueprintInspection) domain.BlueprintInspection {
	r.Names = append([]string(nil), r.Names...)
	if r.Names != nil && len(r.Names) == 0 {
		r.Names = nil
	}
	if r.Entities != nil {
		r.Entities = append([]byte(nil), r.Entities...)
	}
	if r.Summary != nil {
		s := *r.Summary
		s.EntityCounts = cloneMap(s.EntityCounts)
		s.Recipes = cloneMap(s.Recipes)
		s.Tiles = cloneMap(s.Tiles)
		s.Cost = append([]domain.ItemStack(nil), s.Cost...)
		if s.SnapToGrid != nil {
			p := *s.SnapToGrid
			s.SnapToGrid = &p
		}
		r.Summary = &s
	}
	return r
}

func cloneMap(m map[string]int) map[string]int {
	if m == nil {
		return nil
	}
	o := make(map[string]int, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}
