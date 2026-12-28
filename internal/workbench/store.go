// Package workbench holds decoded blueprints under short handles (b1, b2, ...)
// so the model can query and derive blueprints without carrying their JSON.
package workbench

import (
	"container/list"
	"strconv"
	"sync"

	"bentonroberts.com/factorio/tools/v2/blueprint"
)

// Meta describes where a handle's blueprint came from.
type Meta struct {
	ID     string
	Source string
	Parent string
	// Fetched marks a blueprint that came, directly or by edits, from a web
	// page; using it needs the same requester check as the fetched page.
	Fetched bool
}

type entry struct {
	meta Meta
	env  *blueprint.Envelope
}

// Store is an LRU of handles, shared by all players. Handles are lost on restart.
type Store struct {
	mu   sync.Mutex
	max  int
	next int
	lru  *list.List
	byID map[string]*list.Element
}

// New returns a store that keeps the max most recently used handles.
func New(max int) *Store {
	return &Store{max: max, lru: list.New(), byID: map[string]*list.Element{}}
}

// Put stores env, which must not be changed afterwards, under a new handle;
// m.ID is set to it and returned.
func (s *Store) Put(env *blueprint.Envelope, m Meta) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	id := "b" + strconv.Itoa(s.next)
	m.ID = id
	s.byID[id] = s.lru.PushFront(&entry{m, env})
	for s.lru.Len() > s.max {
		old := s.lru.Remove(s.lru.Back()).(*entry)
		delete(s.byID, old.meta.ID)
	}
	return id
}

// Get returns a handle's blueprint and marks it recently used.
func (s *Store) Get(id string) (*blueprint.Envelope, Meta, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	el, ok := s.byID[id]
	if !ok {
		return nil, Meta{}, false
	}
	s.lru.MoveToFront(el)
	e := el.Value.(*entry)
	return e.env, e.meta, true
}
