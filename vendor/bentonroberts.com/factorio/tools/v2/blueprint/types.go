package blueprint

import "encoding/json"

// Envelope is the top-level exchange-string payload: exactly one of
// Blueprint or Book is set.
type Envelope struct {
	Blueprint *Blueprint                 `json:"blueprint,omitempty"`
	Book      *Book                      `json:"blueprint_book,omitempty"`
	Extra     map[string]json.RawMessage `json:"-"`
}

func (e *Envelope) UnmarshalJSON(data []byte) error {
	type alias Envelope
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*e = Envelope(a)
	e.Extra = extra
	return nil
}

func (e Envelope) MarshalJSON() ([]byte, error) {
	type alias Envelope
	return marshalWithExtra(alias(e), e.Extra)
}

// Blueprint is a single blueprint payload.
type Blueprint struct {
	Item        string                     `json:"item,omitempty"`
	Label       string                     `json:"label,omitempty"`
	Description string                     `json:"description,omitempty"`
	Icons       []Icon                     `json:"icons,omitempty"`
	Entities    []Entity                   `json:"entities,omitempty"`
	Tiles       []Tile                     `json:"tiles,omitempty"`
	Version     uint64                     `json:"version,omitempty"`
	Extra       map[string]json.RawMessage `json:"-"`
}

func (b *Blueprint) UnmarshalJSON(data []byte) error {
	type alias Blueprint
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*b = Blueprint(a)
	b.Extra = extra
	return nil
}

func (b Blueprint) MarshalJSON() ([]byte, error) {
	type alias Blueprint
	return marshalWithExtra(alias(b), b.Extra)
}

// Book is a blueprint book payload.
type Book struct {
	Item        string                     `json:"item,omitempty"`
	Label       string                     `json:"label,omitempty"`
	Blueprints  []BookChild                `json:"blueprints,omitempty"`
	ActiveIndex int                        `json:"active_index,omitempty"`
	Icons       []Icon                     `json:"icons,omitempty"`
	Version     uint64                     `json:"version,omitempty"`
	Extra       map[string]json.RawMessage `json:"-"`
}

func (b *Book) UnmarshalJSON(data []byte) error {
	type alias Book
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*b = Book(a)
	b.Extra = extra
	return nil
}

func (b Book) MarshalJSON() ([]byte, error) {
	type alias Book
	return marshalWithExtra(alias(b), b.Extra)
}

// BookChild is one entry in a Book's Blueprints slice: exactly one of
// Blueprint or Book is set.
type BookChild struct {
	Index     int                        `json:"index"`
	Blueprint *Blueprint                 `json:"blueprint,omitempty"`
	Book      *Book                      `json:"blueprint_book,omitempty"`
	Extra     map[string]json.RawMessage `json:"-"`
}

func (c *BookChild) UnmarshalJSON(data []byte) error {
	type alias BookChild
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*c = BookChild(a)
	c.Extra = extra
	return nil
}

func (c BookChild) MarshalJSON() ([]byte, error) {
	type alias BookChild
	return marshalWithExtra(alias(c), c.Extra)
}

// Entity is one entity placed in a Blueprint.
type Entity struct {
	EntityNumber   int                        `json:"entity_number"`
	Name           string                     `json:"name"`
	Position       Position                   `json:"position"`
	Direction      int                        `json:"direction,omitempty"`
	Quality        string                     `json:"quality,omitempty"`
	Items          []InsertPlan               `json:"items,omitempty"`
	RequestFilters *LogisticSections          `json:"request_filters,omitempty"`
	Extra          map[string]json.RawMessage `json:"-"`
}

func (e *Entity) UnmarshalJSON(data []byte) error {
	type alias Entity
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*e = Entity(a)
	e.Extra = extra
	return nil
}

func (e Entity) MarshalJSON() ([]byte, error) {
	type alias Entity
	return marshalWithExtra(alias(e), e.Extra)
}

// Position is a 2D map coordinate.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Icon is one entry in a Blueprint's or Book's icon set.
type Icon struct {
	Index  int                        `json:"index"`
	Signal SignalID                   `json:"signal"`
	Extra  map[string]json.RawMessage `json:"-"`
}

func (i *Icon) UnmarshalJSON(data []byte) error {
	type alias Icon
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*i = Icon(a)
	i.Extra = extra
	return nil
}

func (i Icon) MarshalJSON() ([]byte, error) {
	type alias Icon
	return marshalWithExtra(alias(i), i.Extra)
}

// SignalID identifies a virtual/item/fluid signal.
type SignalID struct {
	Type    string                     `json:"type,omitempty"`
	Name    string                     `json:"name"`
	Quality string                     `json:"quality,omitempty"`
	Extra   map[string]json.RawMessage `json:"-"`
}

func (s *SignalID) UnmarshalJSON(data []byte) error {
	type alias SignalID
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*s = SignalID(a)
	s.Extra = extra
	return nil
}

func (s SignalID) MarshalJSON() ([]byte, error) {
	type alias SignalID
	return marshalWithExtra(alias(s), s.Extra)
}

// Tile is one tile placed in a Blueprint.
type Tile struct {
	Name     string                     `json:"name"`
	Position Position                   `json:"position"`
	Extra    map[string]json.RawMessage `json:"-"`
}

func (t *Tile) UnmarshalJSON(data []byte) error {
	type alias Tile
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*t = Tile(a)
	t.Extra = extra
	return nil
}

func (t Tile) MarshalJSON() ([]byte, error) {
	type alias Tile
	return marshalWithExtra(alias(t), t.Extra)
}

// ItemID identifies an item, optionally qualified.
type ItemID struct {
	Name    string `json:"name"`
	Quality string `json:"quality,omitempty"`
}

// InsertPlan describes items to insert into an entity's inventories.
type InsertPlan struct {
	ID    ItemID                     `json:"id"`
	Items InventorySpec              `json:"items"`
	Extra map[string]json.RawMessage `json:"-"`
}

func (p *InsertPlan) UnmarshalJSON(data []byte) error {
	type alias InsertPlan
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*p = InsertPlan(a)
	p.Extra = extra
	return nil
}

func (p InsertPlan) MarshalJSON() ([]byte, error) {
	type alias InsertPlan
	return marshalWithExtra(alias(p), p.Extra)
}

// InventorySpec describes where inserted items land.
type InventorySpec struct {
	InInventory []InventoryPosition        `json:"in_inventory,omitempty"`
	GridCount   int                        `json:"grid_count,omitempty"`
	Extra       map[string]json.RawMessage `json:"-"`
}

func (s *InventorySpec) UnmarshalJSON(data []byte) error {
	type alias InventorySpec
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*s = InventorySpec(a)
	s.Extra = extra
	return nil
}

func (s InventorySpec) MarshalJSON() ([]byte, error) {
	type alias InventorySpec
	return marshalWithExtra(alias(s), s.Extra)
}

// InventoryPosition is one inventory slot target. Count defaults to 1 when nil.
type InventoryPosition struct {
	Inventory int                        `json:"inventory"`
	Stack     int                        `json:"stack"`
	Count     *int                       `json:"count,omitempty"`
	Extra     map[string]json.RawMessage `json:"-"`
}

func (p *InventoryPosition) UnmarshalJSON(data []byte) error {
	type alias InventoryPosition
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*p = InventoryPosition(a)
	p.Extra = extra
	return nil
}

func (p InventoryPosition) MarshalJSON() ([]byte, error) {
	type alias InventoryPosition
	return marshalWithExtra(alias(p), p.Extra)
}

// LogisticSections holds an entity's logistic request configuration.
type LogisticSections struct {
	Sections           []Section                  `json:"sections,omitempty"`
	RequestFromBuffers bool                       `json:"request_from_buffers,omitempty"`
	TrashNotRequested  bool                       `json:"trash_not_requested,omitempty"`
	Extra              map[string]json.RawMessage `json:"-"`
}

func (l *LogisticSections) UnmarshalJSON(data []byte) error {
	type alias LogisticSections
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*l = LogisticSections(a)
	l.Extra = extra
	return nil
}

func (l LogisticSections) MarshalJSON() ([]byte, error) {
	type alias LogisticSections
	return marshalWithExtra(alias(l), l.Extra)
}

// Section is one logistic request group.
type Section struct {
	Index      int                        `json:"index"`
	Group      string                     `json:"group,omitempty"`
	Filters    []Filter                   `json:"filters,omitempty"`
	Multiplier float64                    `json:"multiplier,omitempty"`
	Active     *bool                      `json:"active,omitempty"`
	Extra      map[string]json.RawMessage `json:"-"`
}

func (s *Section) UnmarshalJSON(data []byte) error {
	type alias Section
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*s = Section(a)
	s.Extra = extra
	return nil
}

func (s Section) MarshalJSON() ([]byte, error) {
	type alias Section
	return marshalWithExtra(alias(s), s.Extra)
}

// Filter is one logistic request line item.
type Filter struct {
	Index                int                        `json:"index"`
	Type                 string                     `json:"type,omitempty"`
	Name                 string                     `json:"name,omitempty"`
	Quality              string                     `json:"quality,omitempty"`
	Comparator           string                     `json:"comparator,omitempty"`
	Count                int                        `json:"count"`
	MaxCount             *int                       `json:"max_count,omitempty"`
	MinimumDeliveryCount *int                       `json:"minimum_delivery_count,omitempty"`
	ImportFrom           string                     `json:"import_from,omitempty"`
	Extra                map[string]json.RawMessage `json:"-"`
}

func (f *Filter) UnmarshalJSON(data []byte) error {
	type alias Filter
	var a alias
	extra, err := unmarshalWithExtra(data, &a)
	if err != nil {
		return err
	}
	*f = Filter(a)
	f.Extra = extra
	return nil
}

func (f Filter) MarshalJSON() ([]byte, error) {
	type alias Filter
	return marshalWithExtra(alias(f), f.Extra)
}
