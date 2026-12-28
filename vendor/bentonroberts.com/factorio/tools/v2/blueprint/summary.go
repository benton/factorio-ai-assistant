package blueprint

import "strings"

// Summary is a token-cheap overview of a blueprint.
type Summary struct {
	Label       string         `json:"label,omitempty"`
	Entities    int            `json:"entities"`
	ByName      map[string]int `json:"by_name"`
	Recipes     map[string]int `json:"recipes,omitempty"`
	Combinators map[string]int `json:"combinators,omitempty"`
	Wires       map[string]int `json:"wires,omitempty"`
	Modules     map[string]int `json:"modules,omitempty"`
	Tiles       map[string]int `json:"tiles,omitempty"`
	Min         Position       `json:"min"`
	Max         Position       `json:"max"`
}

func inc(m *map[string]int, k string, n int) {
	if *m == nil {
		*m = map[string]int{}
	}
	(*m)[k] += n
}

// Summarize counts a blueprint's entities, recipes, combinators, wires by
// colour, modules and tiles, and finds the bounding box of entity positions.
func Summarize(bp *Blueprint) Summary {
	s := Summary{Label: bp.Label, Entities: len(bp.Entities), ByName: map[string]int{}}
	for i := range bp.Entities {
		e := &bp.Entities[i]
		s.ByName[e.Name]++
		if r, q := e.Recipe(); r != "" {
			inc(&s.Recipes, signalText(r, q), 1)
		}
		if strings.HasSuffix(e.Name, "-combinator") {
			inc(&s.Combinators, e.Name, 1)
		}
		for k, n := range e.Modules() {
			inc(&s.Modules, k, n)
		}
		p := e.Position
		if i == 0 {
			s.Min, s.Max = p, p
		}
		s.Min.X, s.Min.Y = min(s.Min.X, p.X), min(s.Min.Y, p.Y)
		s.Max.X, s.Max.Y = max(s.Max.X, p.X), max(s.Max.Y, p.Y)
	}
	ws, _ := bp.Wires()
	for _, w := range ws {
		inc(&s.Wires, w.Color(), 1)
	}
	for _, t := range bp.Tiles {
		inc(&s.Tiles, t.Name, 1)
	}
	return s
}
