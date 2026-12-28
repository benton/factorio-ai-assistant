package domain

import (
	"errors"
	"reflect"
	"testing"
)

func TestBlueprintRoundTrip(t *testing.T) {
	bp := Blueprint{Label: "belt pair", Entities: []Entity{
		{Name: "transport-belt", Position: Position{0.5, 0.5}, Direction: East},
		{Name: "transport-belt", Position: Position{1.5, 0.5}, Direction: East},
		{Name: "stone-furnace", Position: Position{3, 3}},
	}}
	s, err := bp.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if s[0] != '0' {
		t.Fatalf("missing version byte: %q", s[:8])
	}
	got, err := DecodeBlueprint(s)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, bp) {
		t.Fatalf("round trip\nwant %+v\n got %+v", bp, got)
	}
}

func TestBlueprintValidate(t *testing.T) {
	cases := map[string]Blueprint{
		"empty":   {},
		"no name": {Entities: []Entity{{Position: Position{0, 0}}}},
		"bad dir": {Entities: []Entity{{Name: "transport-belt", Direction: 16}}},
		"too big": {Entities: make([]Entity, MaxEntities+1)},
	}
	for name, bp := range cases {
		if _, err := bp.Encode(); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestGameErrorIs(t *testing.T) {
	var err error = &GameError{Code: CodeCursorBusy, Message: "cursor holds iron-plate"}
	if !errors.Is(err, ErrCursorBusy) || errors.Is(err, ErrNoCharacter) {
		t.Fatal("errors.Is must match on code only")
	}
}
