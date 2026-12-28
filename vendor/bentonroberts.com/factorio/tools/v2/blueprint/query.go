package blueprint

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
)

// Box is an inclusive area of map positions.
type Box struct {
	Min Position `json:"min"`
	Max Position `json:"max"`
}

func (b Box) contains(p Position) bool {
	return p.X >= b.Min.X && p.X <= b.Max.X && p.Y >= b.Min.Y && p.Y <= b.Max.Y
}

// Select picks entities; every field given must match. Names are
// path.Match globs ("*-inserter"). Signal matches an entity whose settings,
// filters, requests or items name it.
type Select struct {
	Numbers []int    `json:"numbers,omitempty"`
	Names   []string `json:"names,omitempty"`
	Area    *Box     `json:"area,omitempty"`
	Recipe  string   `json:"recipe,omitempty"`
	Signal  string   `json:"signal,omitempty"`
}

// Row is one queried entity in compact form.
type Row struct {
	Number   int      `json:"n"`
	Name     string   `json:"name"`
	Pos      Position `json:"pos"`
	Dir      int      `json:"dir,omitempty"`
	Quality  string   `json:"quality,omitempty"`
	Settings string   `json:"settings,omitempty"`
	Wires    []string `json:"wires,omitempty"`
}

// Match reports whether e satisfies the selection.
func (s Select) Match(e *Entity) bool {
	if len(s.Numbers) > 0 && !slices.Contains(s.Numbers, e.EntityNumber) {
		return false
	}
	if len(s.Names) > 0 && !slices.ContainsFunc(s.Names, func(g string) bool { ok, _ := path.Match(g, e.Name); return ok }) {
		return false
	}
	if s.Area != nil && !s.Area.contains(e.Position) {
		return false
	}
	if s.Recipe != "" {
		if r, _ := e.Recipe(); r != s.Recipe {
			return false
		}
	}
	return s.Signal == "" || mentions(e, s.Signal)
}

// mentions reports whether any object nested in e, other than e itself,
// has "name" equal to signal.
func mentions(e *Entity, signal string) bool {
	b, err := json.Marshal(e)
	if err != nil {
		return false
	}
	var top map[string]any
	if json.Unmarshal(b, &top) != nil {
		return false
	}
	delete(top, "name")
	var walk func(v any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			if x["name"] == signal {
				return true
			}
			for _, c := range x {
				if walk(c) {
					return true
				}
			}
		case []any:
			return slices.ContainsFunc(x, walk)
		}
		return false
	}
	return walk(top)
}

// wireRows renders the circuit wires of entity n as "<colour> [side]→#m [side]";
// sides (in/out) are shown only for combinators with both. Copper is left out.
func wireRows(ws []Wire, names map[int]string, n int) []string {
	side := func(num, conn int) string {
		if !twoSided(names[num]) {
			return ""
		}
		if conn >= 3 {
			return "out"
		}
		return "in"
	}
	var out []string
	for _, w := range ws {
		own, ownConn, other, otherConn := w.A, w.AConn, w.B, w.BConn
		if w.B == n {
			own, ownConn, other, otherConn = w.B, w.BConn, w.A, w.AConn
		} else if w.A != n {
			continue
		}
		c := connColor(ownConn)
		if c == "copper" {
			continue
		}
		t := c
		if s := side(own, ownConn); s != "" {
			t += " " + s
		}
		t += fmt.Sprintf("→#%d", other)
		if s := side(other, otherConn); s != "" {
			t += " " + s
		}
		out = append(out, t)
	}
	return out
}

// Query returns the entities that match sel, in blueprint order.
func Query(bp *Blueprint, sel Select) []Row {
	ws, _ := bp.Wires()
	names := make(map[int]string, len(bp.Entities))
	for _, e := range bp.Entities {
		names[e.EntityNumber] = e.Name
	}
	var rows []Row
	for i := range bp.Entities {
		e := &bp.Entities[i]
		if !sel.Match(e) {
			continue
		}
		rows = append(rows, Row{Number: e.EntityNumber, Name: e.Name, Pos: e.Position, Dir: e.Direction,
			Quality: e.Quality, Settings: Describe(e), Wires: wireRows(ws, names, e.EntityNumber)})
	}
	return rows
}
