package blueprint

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// getExtra decodes e.Extra[key] into v; false when the key is absent.
func (e *Entity) getExtra(key string, v any) (bool, error) {
	raw, ok := e.Extra[key]
	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return true, fmt.Errorf("entity %d %s: %w", e.EntityNumber, key, err)
	}
	return true, nil
}

// setExtra stores v under key; a nil v removes the key.
func (e *Entity) setExtra(key string, v any) error {
	if v == nil {
		delete(e.Extra, key)
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if e.Extra == nil {
		e.Extra = map[string]json.RawMessage{}
	}
	e.Extra[key] = raw
	return nil
}

// Recipe returns the entity's recipe and its quality ("" when unset).
func (e *Entity) Recipe() (name, quality string) {
	e.getExtra("recipe", &name)
	e.getExtra("recipe_quality", &quality)
	return name, quality
}

// SetRecipe sets the recipe; an empty name clears it, an empty quality
// clears recipe_quality.
func (e *Entity) SetRecipe(name, quality string) error {
	var n, q any
	if name != "" {
		n = name
		if quality != "" {
			q = quality
		}
	}
	if err := e.setExtra("recipe", n); err != nil {
		return err
	}
	return e.setExtra("recipe_quality", q)
}

// ControlBehavior returns the entity's circuit settings, or nil when it has none.
func (e *Entity) ControlBehavior() (*ControlBehavior, error) {
	var cb ControlBehavior
	ok, err := e.getExtra("control_behavior", &cb)
	if !ok || err != nil {
		return nil, err
	}
	return &cb, nil
}

// SetControlBehavior replaces the circuit settings; nil removes them.
func (e *Entity) SetControlBehavior(cb *ControlBehavior) error {
	if cb == nil {
		return e.setExtra("control_behavior", nil)
	}
	return e.setExtra("control_behavior", cb)
}

// Filters returns the item filters (a splitter's single "filter" included)
// and the filter mode ("whitelist" when unset).
func (e *Entity) Filters() ([]ItemFilter, string, error) {
	var fs []ItemFilter
	if _, err := e.getExtra("filters", &fs); err != nil {
		return nil, "", err
	}
	var one ItemFilter
	if ok, err := e.getExtra("filter", &one); err != nil {
		return nil, "", err
	} else if ok && one.Name != "" {
		fs = append(fs, one)
	}
	mode := "whitelist"
	e.getExtra("filter_mode", &mode)
	return fs, mode, nil
}

// SetFilters replaces the item filters. Mode "blacklist" is written as such;
// any other mode drops filter_mode (the game's default whitelist). No filters
// clears use_filters too.
func (e *Entity) SetFilters(fs []ItemFilter, mode string) error {
	if len(fs) == 0 {
		for _, k := range []string{"filters", "use_filters", "filter_mode"} {
			delete(e.Extra, k)
		}
		return nil
	}
	for i := range fs {
		fs[i].Index = i + 1
	}
	if err := e.setExtra("filters", fs); err != nil {
		return err
	}
	if err := e.setExtra("use_filters", true); err != nil {
		return err
	}
	var m any
	if mode == "blacklist" {
		m = mode
	}
	return e.setExtra("filter_mode", m)
}

// Modules counts the module items the entity's insert plan holds.
func (e *Entity) Modules() map[string]int {
	var out map[string]int
	for _, p := range e.Items {
		if !strings.Contains(p.ID.Name, "module") {
			continue
		}
		if out == nil {
			out = map[string]int{}
		}
		key := signalText(p.ID.Name, p.ID.Quality)
		for _, pos := range p.Items.InInventory {
			n := 1
			if pos.Count != nil {
				n = *pos.Count
			}
			out[key] += n
		}
	}
	return out
}

// Wire is one blueprint wire: [A, AConn, B, BConn] in the exchange JSON.
// Connector ids: 1 red and 2 green (input side of a combinator), 3 red and
// 4 green (combinator output), 5 and 6 copper.
type Wire struct{ A, AConn, B, BConn int }

func (w Wire) MarshalJSON() ([]byte, error) {
	return json.Marshal([4]int{w.A, w.AConn, w.B, w.BConn})
}

func (w *Wire) UnmarshalJSON(data []byte) error {
	var a [4]int
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*w = Wire{a[0], a[1], a[2], a[3]}
	return nil
}

// connColor names the wire colour of a connector id.
func connColor(c int) string {
	switch c {
	case 1, 3:
		return "red"
	case 2, 4:
		return "green"
	}
	return "copper"
}

// Color is the wire's colour, from its A connector.
func (w Wire) Color() string { return connColor(w.AConn) }

// Wires returns the blueprint's wires.
func (b *Blueprint) Wires() ([]Wire, error) {
	raw, ok := b.Extra["wires"]
	if !ok {
		return nil, nil
	}
	var ws []Wire
	if err := json.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("wires: %w", err)
	}
	return ws, nil
}

// SetWires replaces the blueprint's wires; none removes the key.
func (b *Blueprint) SetWires(ws []Wire) error {
	if len(ws) == 0 {
		delete(b.Extra, "wires")
		return nil
	}
	raw, err := json.Marshal(ws)
	if err != nil {
		return err
	}
	if b.Extra == nil {
		b.Extra = map[string]json.RawMessage{}
	}
	b.Extra["wires"] = raw
	return nil
}

// twoSided reports whether an entity has separate input and output connectors.
func twoSided(name string) bool {
	switch name {
	case "decider-combinator", "arithmetic-combinator", "selector-combinator":
		return true
	}
	return false
}

func sortedCounts(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s×%d", k, m[k])
	}
	return strings.Join(parts, ", ")
}
