package blueprint

import "fmt"

// GameVersion2_1 is Factorio 2.1.0.0 packed as a blueprint version.
const GameVersion2_1 uint64 = 2<<48 | 1<<32

// EntitySpec describes one entity of a new blueprint.
type EntitySpec struct {
	Name      string   `json:"name"`
	Position  Position `json:"position"`
	Direction int      `json:"direction,omitempty"`
	Quality   string   `json:"quality,omitempty"`
	Settings  Settings `json:"settings,omitzero"`
}

// BuildSpec describes a new blueprint. Entities are numbered from 1 in order;
// wires refer to those numbers.
type BuildSpec struct {
	Label       string       `json:"label,omitempty"`
	Description string       `json:"description,omitempty"`
	Icons       []string     `json:"icons,omitempty"`
	Entities    []EntitySpec `json:"entities"`
	Wires       []WireSpec   `json:"wires,omitempty"`
	Tiles       []Tile       `json:"tiles,omitempty"`
}

func newEntity(n int, s EntitySpec, names Names, d *Diff) (Entity, error) {
	if s.Name == "" {
		return Entity{}, fmt.Errorf("entity %d: name is required", n)
	}
	if s.Direction < 0 || s.Direction > 15 {
		return Entity{}, fmt.Errorf("entity %d: direction %d is not 0..15", n, s.Direction)
	}
	e := Entity{EntityNumber: n, Name: s.Name, Position: s.Position, Direction: s.Direction, Quality: s.Quality}
	if err := configure(&e, s.Settings, names, d); err != nil {
		return Entity{}, err
	}
	return e, nil
}

// Build makes a full-fidelity blueprint from spec.
func Build(spec BuildSpec) (*Blueprint, error) {
	if len(spec.Entities) == 0 {
		return nil, fmt.Errorf("blueprint has no entities")
	}
	bp := &Blueprint{Item: "blueprint", Label: spec.Label, Description: spec.Description, Version: GameVersion2_1, Tiles: spec.Tiles}
	var d Diff
	for i, s := range spec.Entities {
		e, err := newEntity(i+1, s, nil, &d)
		if err != nil {
			return nil, err
		}
		bp.Entities = append(bp.Entities, e)
	}
	if len(spec.Icons) > 0 {
		bp.Icons = icons(spec.Icons)
	} else {
		bp.Icons = icons([]string{spec.Entities[0].Name})
	}
	var ws []Wire
	for _, s := range spec.Wires {
		w, err := resolveWire(bp, s)
		if err != nil {
			return nil, err
		}
		ws = append(ws, w)
	}
	return bp, bp.SetWires(ws)
}
