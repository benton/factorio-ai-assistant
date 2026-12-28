package workbench

import (
	"testing"

	"bentonroberts.com/factorio/tools/v2/blueprint"
)

func TestPutGetAndEviction(t *testing.T) {
	s := New(2)
	env := &blueprint.Envelope{Blueprint: &blueprint.Blueprint{Label: "a"}}
	a := s.Put(env, Meta{Source: "library 1"})
	b := s.Put(env, Meta{Source: "edit of " + a, Parent: a})
	if a != "b1" || b != "b2" {
		t.Fatalf("ids %s %s", a, b)
	}
	got, m, ok := s.Get(b)
	if !ok || got != env || m.Parent != a || m.Source != "edit of b1" || m.ID != b {
		t.Fatalf("Get(%s) = %v %+v %v", b, got, m, ok)
	}
	s.Get(a) // a is now most recent; c evicts b
	s.Put(env, Meta{Source: "new"})
	if _, _, ok := s.Get(b); ok {
		t.Error("b2 should be evicted")
	}
	if _, _, ok := s.Get(a); !ok {
		t.Error("b1 should survive")
	}
}
