package blueprint

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Names checks names against a game catalogue; gamedata.Catalog satisfies it.
type Names interface {
	IsItem(name string) bool
	IsQuality(name string) bool
}

// Settings are entity settings an op or a built entity can set. Only the
// fields given are applied.
type Settings struct {
	Recipe        string                `json:"recipe,omitempty"`
	RecipeQuality string                `json:"recipe_quality,omitempty"`
	Decider       *DeciderConditions    `json:"decider,omitempty"`
	Arithmetic    *ArithmeticConditions `json:"arithmetic,omitempty"`
	Sections      []Section             `json:"sections,omitempty"`
	Filters       []ItemFilter          `json:"filters,omitempty"`
	FilterMode    string                `json:"filter_mode,omitempty"`
	Modules       map[string]int        `json:"modules,omitempty"`
}

// WireSpec names a circuit wire between entities A and B. Sides are "in"
// (default) or "out"; "out" exists only on decider, arithmetic and selector
// combinators.
type WireSpec struct {
	A     int    `json:"a"`
	B     int    `json:"b"`
	Color string `json:"color"`
	ASide string `json:"a_side,omitempty"`
	BSide string `json:"b_side,omitempty"`
}

// Op is one edit. Op names: set_recipe, set_decider, set_arithmetic,
// set_constant, set_filters, set_modules (Select + Settings); wire_add,
// wire_remove (Wire); add_entity (Entity); move (Select, DX, DY); rotate
// (Select, Direction); delete (Select); replace_signal (From, To, optional
// Select); set_meta (Label, Description, Icons); translate (DX, DY).
type Op struct {
	Op          string      `json:"op"`
	Select      *Select     `json:"select,omitempty"`
	Settings    Settings    `json:"settings,omitzero"`
	Wire        *WireSpec   `json:"wire,omitempty"`
	Entity      *EntitySpec `json:"entity,omitempty"`
	DX          float64     `json:"dx,omitempty"`
	DY          float64     `json:"dy,omitempty"`
	Direction   int         `json:"direction,omitempty"`
	From        string      `json:"from,omitempty"`
	To          string      `json:"to,omitempty"`
	Label       string      `json:"label,omitempty"`
	Description string      `json:"description,omitempty"`
	Icons       []string    `json:"icons,omitempty"`
}

// Diff says what Apply changed.
type Diff struct {
	Changed  int      `json:"changed"`
	Lines    []string `json:"lines,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// maxDiffLines caps Diff.Lines; Changed still counts everything.
const maxDiffLines = 30

func (d *Diff) line(format string, a ...any) {
	d.Changed++
	if len(d.Lines) < maxDiffLines {
		d.Lines = append(d.Lines, fmt.Sprintf(format, a...))
	}
}

func (d *Diff) warn(w string) {
	if !slices.Contains(d.Warnings, w) {
		d.Warnings = append(d.Warnings, w)
	}
}

func clone(bp *Blueprint) (*Blueprint, error) {
	b, err := json.Marshal(bp)
	if err != nil {
		return nil, err
	}
	var out Blueprint
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Apply runs ops in order on a copy of bp and returns the copy and a diff.
// bp is never changed. names may be nil to skip name checks.
func Apply(bp *Blueprint, ops []Op, names Names) (*Blueprint, Diff, error) {
	out, err := clone(bp)
	if err != nil {
		return nil, Diff{}, err
	}
	var d Diff
	for i, op := range ops {
		if err := applyOne(out, op, names, &d); err != nil {
			return nil, Diff{}, fmt.Errorf("ops[%d] %s: %w", i, op.Op, err)
		}
	}
	return out, d, nil
}

func selected(bp *Blueprint, s *Select) ([]*Entity, error) {
	if s == nil {
		return nil, fmt.Errorf("select is required")
	}
	var es []*Entity
	for i := range bp.Entities {
		if s.Match(&bp.Entities[i]) {
			es = append(es, &bp.Entities[i])
		}
	}
	if len(es) == 0 {
		return nil, fmt.Errorf("select matched no entities")
	}
	return es, nil
}

func applyOne(bp *Blueprint, op Op, names Names, d *Diff) error {
	switch op.Op {
	case "set_recipe", "set_decider", "set_arithmetic", "set_constant", "set_filters", "set_modules":
		es, err := selected(bp, op.Select)
		if err != nil {
			return err
		}
		s := only(op.Op, op.Settings)
		for _, e := range es {
			before := Describe(e)
			if err := configure(e, s, names, d); err != nil {
				return err
			}
			d.line("#%d %s: %s ⇒ %s", e.EntityNumber, e.Name, orNone(before), Describe(e))
		}
	case "wire_add", "wire_remove":
		if op.Wire == nil {
			return fmt.Errorf("wire is required")
		}
		w, err := resolveWire(bp, *op.Wire)
		if err != nil {
			return err
		}
		ws, err := bp.Wires()
		if err != nil {
			return err
		}
		i := slices.IndexFunc(ws, func(x Wire) bool { return x == w || x == Wire{w.B, w.BConn, w.A, w.AConn} })
		if op.Op == "wire_add" {
			if i >= 0 {
				d.warn(fmt.Sprintf("wire #%d-#%d %s already exists", w.A, w.B, w.Color()))
				return nil
			}
			ws = append(ws, w)
		} else {
			if i < 0 {
				return fmt.Errorf("no %s wire between #%d and #%d", w.Color(), w.A, w.B)
			}
			ws = slices.Delete(ws, i, i+1)
		}
		d.line("%s %s #%d-#%d", strings.TrimPrefix(op.Op, "wire_"), w.Color(), w.A, w.B)
		return bp.SetWires(ws)
	case "add_entity":
		if op.Entity == nil {
			return fmt.Errorf("entity is required")
		}
		n := 0
		for _, e := range bp.Entities {
			n = max(n, e.EntityNumber)
		}
		e, err := newEntity(n+1, *op.Entity, names, d)
		if err != nil {
			return err
		}
		bp.Entities = append(bp.Entities, e)
		d.line("#%d %s added at (%g, %g)", e.EntityNumber, e.Name, e.Position.X, e.Position.Y)
	case "move", "rotate":
		es, err := selected(bp, op.Select)
		if err != nil {
			return err
		}
		if op.Op == "rotate" && (op.Direction < 0 || op.Direction > 15) {
			return fmt.Errorf("direction %d is not 0..15", op.Direction)
		}
		for _, e := range es {
			if op.Op == "move" {
				e.Position.X += op.DX
				e.Position.Y += op.DY
				d.line("#%d %s moved to (%g, %g)", e.EntityNumber, e.Name, e.Position.X, e.Position.Y)
			} else {
				e.Direction = op.Direction
				d.line("#%d %s faces %d", e.EntityNumber, e.Name, e.Direction)
			}
		}
	case "delete":
		es, err := selected(bp, op.Select)
		if err != nil {
			return err
		}
		gone := map[int]bool{}
		for _, e := range es {
			gone[e.EntityNumber] = true
			d.line("#%d %s deleted", e.EntityNumber, e.Name)
		}
		return deleteEntities(bp, gone)
	case "replace_signal":
		return replaceSignal(bp, op, names, d)
	case "set_meta":
		if op.Label != "" {
			bp.Label = op.Label
		}
		if op.Description != "" {
			bp.Description = op.Description
		}
		if len(op.Icons) > 0 {
			bp.Icons = icons(op.Icons)
		}
		d.line("label %q, %d icons", bp.Label, len(bp.Icons))
	case "translate":
		for i := range bp.Entities {
			bp.Entities[i].Position.X += op.DX
			bp.Entities[i].Position.Y += op.DY
		}
		for i := range bp.Tiles {
			bp.Tiles[i].Position.X += op.DX
			bp.Tiles[i].Position.Y += op.DY
		}
		d.line("translated by (%g, %g)", op.DX, op.DY)
	default:
		return fmt.Errorf("unknown op")
	}
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

// only keeps the Settings field a set_* op is about.
func only(op string, s Settings) Settings {
	switch op {
	case "set_recipe":
		return Settings{Recipe: s.Recipe, RecipeQuality: s.RecipeQuality}
	case "set_decider":
		return Settings{Decider: orEmpty(s.Decider)}
	case "set_arithmetic":
		return Settings{Arithmetic: orEmpty(s.Arithmetic)}
	case "set_constant":
		if s.Sections == nil {
			s.Sections = []Section{}
		}
		return Settings{Sections: s.Sections}
	case "set_filters":
		if s.Filters == nil {
			s.Filters = []ItemFilter{}
		}
		return Settings{Filters: s.Filters, FilterMode: s.FilterMode}
	case "set_modules":
		if s.Modules == nil {
			s.Modules = map[string]int{}
		}
		return Settings{Modules: s.Modules}
	}
	return s
}

func orEmpty[T any](p *T) *T {
	if p == nil {
		return new(T)
	}
	return p
}

// splitQ splits "name@quality".
func splitQ(s string) (string, string) {
	n, q, _ := strings.Cut(s, "@")
	return n, q
}

func checkItem(names Names, d *Diff, name, quality string) {
	if names == nil || name == "" {
		return
	}
	if !names.IsItem(name) {
		d.warn("unknown item " + name)
	}
	if quality != "" && !names.IsQuality(quality) {
		d.warn("unknown quality " + quality)
	}
}

func checkSignal(names Names, d *Diff, s *SignalID) {
	if s != nil && (s.Type == "" || s.Type == "item") {
		checkItem(names, d, s.Name, s.Quality)
	}
}

func cbOf(e *Entity, kind string) (*ControlBehavior, error) {
	if kind != "" && e.Name != kind {
		return nil, fmt.Errorf("#%d is a %s, not a %s", e.EntityNumber, e.Name, kind)
	}
	cb, err := e.ControlBehavior()
	if cb == nil {
		cb = &ControlBehavior{}
	}
	return cb, err
}

// configure applies the given settings to e, filling the defaults the game
// writes in its exports (filter quality "normal", comparator "=").
func configure(e *Entity, s Settings, names Names, d *Diff) error {
	if s.Recipe != "" {
		checkItem(names, d, "", s.RecipeQuality)
		if err := e.SetRecipe(s.Recipe, s.RecipeQuality); err != nil {
			return err
		}
	}
	if s.Decider != nil {
		cb, err := cbOf(e, "decider-combinator")
		if err != nil {
			return err
		}
		dc := *s.Decider
		if dc.ElseOutputs == nil {
			if cb.Decider != nil && cb.Decider.ElseOutputs != nil {
				dc.ElseOutputs = cb.Decider.ElseOutputs
			} else {
				dc.ElseOutputs = &[]DeciderOutput{}
			}
		}
		for _, c := range dc.Conditions {
			checkSignal(names, d, c.FirstSignal)
			checkSignal(names, d, c.SecondSignal)
		}
		for _, o := range dc.Outputs {
			checkSignal(names, d, o.Signal)
		}
		cb.Decider = &dc
		if err := e.SetControlBehavior(cb); err != nil {
			return err
		}
	}
	if s.Arithmetic != nil {
		cb, err := cbOf(e, "arithmetic-combinator")
		if err != nil {
			return err
		}
		checkSignal(names, d, s.Arithmetic.FirstSignal)
		checkSignal(names, d, s.Arithmetic.SecondSignal)
		checkSignal(names, d, s.Arithmetic.OutputSignal)
		cb.Arithmetic = s.Arithmetic
		if err := e.SetControlBehavior(cb); err != nil {
			return err
		}
	}
	if s.Sections != nil {
		cb, err := cbOf(e, "constant-combinator")
		if err != nil {
			return err
		}
		secs := slices.Clone(s.Sections)
		for i := range secs {
			secs[i].Index = i + 1
			secs[i].Filters = slices.Clone(secs[i].Filters)
			for j := range secs[i].Filters {
				f := &secs[i].Filters[j]
				f.Index = j + 1
				if f.Quality == "" {
					f.Quality = "normal"
				}
				if f.Comparator == "" {
					f.Comparator = "="
				}
				if f.Type == "" || f.Type == "item" {
					checkItem(names, d, f.Name, f.Quality)
				}
			}
		}
		if cb.Sections == nil {
			cb.Sections = &LogisticSections{}
		}
		cb.Sections.Sections = secs
		if err := e.SetControlBehavior(cb); err != nil {
			return err
		}
	}
	if s.Filters != nil && strings.Contains(e.Name, "splitter") {
		if len(s.Filters) > 1 {
			return fmt.Errorf("#%d %s takes one filter, not %d", e.EntityNumber, e.Name, len(s.Filters))
		}
		var f any
		if len(s.Filters) == 1 {
			x := s.Filters[0]
			x.Index = 0
			if x.Quality == "" {
				x.Quality = "normal"
			}
			if x.Comparator == "" {
				x.Comparator = "="
			}
			checkItem(names, d, x.Name, x.Quality)
			f = splitterFilter{x.Name, x.Quality, x.Comparator}
		}
		if err := e.setExtra("filter", f); err != nil {
			return err
		}
	} else if s.Filters != nil {
		fs := slices.Clone(s.Filters)
		for i := range fs {
			if fs[i].Quality == "" {
				fs[i].Quality = "normal"
			}
			if fs[i].Comparator == "" {
				fs[i].Comparator = "="
			}
			checkItem(names, d, fs[i].Name, fs[i].Quality)
		}
		if err := e.SetFilters(fs, s.FilterMode); err != nil {
			return err
		}
	}
	if s.Modules != nil {
		if err := setModules(e, s.Modules, names, d); err != nil {
			return err
		}
	}
	return nil
}

// splitterFilter is a splitter's single filter, as the game exports it.
type splitterFilter struct {
	Name       string `json:"name"`
	Quality    string `json:"quality,omitempty"`
	Comparator string `json:"comparator,omitempty"`
}

// moduleInventory is the module inventory id of crafting machines and others.
func moduleInventory(e *Entity) (int, error) {
	for _, p := range e.Items {
		if strings.Contains(p.ID.Name, "module") && len(p.Items.InInventory) > 0 {
			return p.Items.InInventory[0].Inventory, nil
		}
	}
	switch {
	case e.Name == "beacon":
		return 1, nil
	case strings.HasSuffix(e.Name, "mining-drill"):
		return 2, nil
	case e.Name == "lab" || e.Name == "biolab":
		return 3, nil
	}
	switch e.Name {
	case "assembling-machine-1", "assembling-machine-2", "assembling-machine-3", "chemical-plant", "oil-refinery",
		"electric-furnace", "centrifuge", "crusher", "biochamber", "electromagnetic-plant", "foundry",
		"cryogenic-plant", "recycler", "rocket-silo":
		return 4, nil
	}
	return 0, fmt.Errorf("#%d %s: no known module slots", e.EntityNumber, e.Name)
}

// setModules replaces the module insert plans with mods ("name[@quality]" → count).
func setModules(e *Entity, mods map[string]int, names Names, d *Diff) error {
	inv, err := moduleInventory(e)
	if err != nil {
		return err
	}
	items := slices.DeleteFunc(slices.Clone(e.Items), func(p InsertPlan) bool { return strings.Contains(p.ID.Name, "module") })
	keys := make([]string, 0, len(mods))
	for k := range mods {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	stack := 0
	for _, k := range keys {
		n, q := splitQ(k)
		checkItem(names, d, n, q)
		p := InsertPlan{ID: ItemID{Name: n, Quality: q}}
		for range mods[k] {
			p.Items.InInventory = append(p.Items.InInventory, InventoryPosition{Inventory: inv, Stack: stack})
			stack++
		}
		items = append(items, p)
	}
	e.Items = items
	return nil
}

func connector(color, side string, name string, num int) (int, error) {
	c := map[string]int{"red": 1, "green": 2}[color]
	if c == 0 {
		return 0, fmt.Errorf("color %q is not red or green", color)
	}
	switch side {
	case "", "in":
	case "out":
		if !twoSided(name) {
			return 0, fmt.Errorf("#%d %s has no output side", num, name)
		}
		c += 2
	default:
		return 0, fmt.Errorf("side %q is not in or out", side)
	}
	return c, nil
}

func resolveWire(bp *Blueprint, s WireSpec) (Wire, error) {
	name := func(n int) string {
		for _, e := range bp.Entities {
			if e.EntityNumber == n {
				return e.Name
			}
		}
		return ""
	}
	an, bn := name(s.A), name(s.B)
	if an == "" || bn == "" {
		return Wire{}, fmt.Errorf("wire #%d-#%d: no such entity", s.A, s.B)
	}
	ac, err := connector(s.Color, s.ASide, an, s.A)
	if err != nil {
		return Wire{}, err
	}
	bc, err := connector(s.Color, s.BSide, bn, s.B)
	if err != nil {
		return Wire{}, err
	}
	return Wire{s.A, ac, s.B, bc}, nil
}

// deleteEntities removes entities and every wire, schedule locomotive and
// stock connection that refers to them. Other entity numbers are kept.
func deleteEntities(bp *Blueprint, gone map[int]bool) error {
	bp.Entities = slices.DeleteFunc(bp.Entities, func(e Entity) bool { return gone[e.EntityNumber] })
	ws, err := bp.Wires()
	if err != nil {
		return err
	}
	if err := bp.SetWires(slices.DeleteFunc(ws, func(w Wire) bool { return gone[w.A] || gone[w.B] })); err != nil {
		return err
	}
	if raw, ok := bp.Extra["schedules"]; ok {
		var ss []map[string]any
		if json.Unmarshal(raw, &ss) == nil {
			for _, s := range ss {
				if locos, ok := s["locomotives"].([]any); ok {
					s["locomotives"] = slices.DeleteFunc(locos, func(v any) bool { f, _ := v.(float64); return gone[int(f)] })
				}
			}
			ss = slices.DeleteFunc(ss, func(s map[string]any) bool { l, _ := s["locomotives"].([]any); return len(l) == 0 })
			if err := setRaw(bp, "schedules", ss); err != nil {
				return err
			}
		}
	}
	if raw, ok := bp.Extra["stock_connections"]; ok {
		var cs []map[string]any
		if json.Unmarshal(raw, &cs) == nil {
			cs = slices.DeleteFunc(cs, func(c map[string]any) bool { f, _ := c["stock"].(float64); return gone[int(f)] })
			for _, c := range cs {
				for k, v := range c {
					if f, ok := v.(float64); ok && k != "stock" && gone[int(f)] {
						delete(c, k)
					}
				}
			}
			if err := setRaw(bp, "stock_connections", cs); err != nil {
				return err
			}
		}
	}
	return nil
}

func setRaw[T any](bp *Blueprint, key string, v []T) error {
	if len(v) == 0 {
		delete(bp.Extra, key)
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	bp.Extra[key] = raw
	return nil
}

func icons(names []string) []Icon {
	out := make([]Icon, len(names))
	for i, n := range names {
		name, q := splitQ(n)
		typ := "item"
		if strings.HasPrefix(name, "signal-") {
			typ = "virtual"
		}
		out[i] = Icon{Index: i + 1, Signal: SignalID{Type: typ, Name: name, Quality: q}}
	}
	return out
}

// signalKeys are the entity keys replace_signal rewrites; insert plans
// (modules, fuel) are physical items and stay.
var signalKeys = []string{"control_behavior", "filters", "filter", "request_filters"}

// replaceSignal renames every signal, filter and request naming From. A From
// without quality matches all qualities and keeps them; with quality it
// matches only that quality ("normal" also matches an absent quality).
func replaceSignal(bp *Blueprint, op Op, names Names, d *Diff) error {
	fromN, fromQ := splitQ(op.From)
	toN, toQ := splitQ(op.To)
	if fromN == "" || toN == "" {
		return fmt.Errorf("from and to are required")
	}
	checkItem(names, d, toN, toQ)
	match := func(m map[string]any) bool {
		if m["name"] != fromN {
			return false
		}
		if fromQ == "" {
			return true
		}
		q, _ := m["quality"].(string)
		return q == fromQ || (q == "" && fromQ == "normal")
	}
	var walk func(v any) int
	walk = func(v any) int {
		n := 0
		switch x := v.(type) {
		case map[string]any:
			if match(x) {
				x["name"] = toN
				if toQ != "" {
					x["quality"] = toQ
				}
				n++
			}
			for _, c := range x {
				n += walk(c)
			}
		case []any:
			for _, c := range x {
				n += walk(c)
			}
		}
		return n
	}
	for i := range bp.Entities {
		e := &bp.Entities[i]
		if op.Select != nil && !op.Select.Match(e) {
			continue
		}
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		n := 0
		for _, k := range signalKeys {
			n += walk(m[k])
		}
		if n == 0 {
			continue
		}
		before := Describe(e)
		b, err = json.Marshal(m)
		if err != nil {
			return err
		}
		var ne Entity
		if err := json.Unmarshal(b, &ne); err != nil {
			return err
		}
		*e = ne
		d.line("#%d %s: %s ⇒ %s", e.EntityNumber, e.Name, orNone(before), Describe(e))
	}
	if op.Select == nil {
		for i := range bp.Icons {
			s := &bp.Icons[i].Signal
			if match(map[string]any{"name": s.Name, "quality": s.Quality}) {
				s.Name = toN
				if toQ != "" {
					s.Quality = toQ
				}
				d.line("icon %d ⇒ %s", bp.Icons[i].Index, signalText(s.Name, s.Quality))
			}
		}
	}
	return nil
}
