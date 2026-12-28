// Package gamedata answers prototype questions (entity -> placing items,
// tile -> item, quality order) from a slim dataset distilled out of the
// game's data-raw dump by cmd/datagen.
package gamedata

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed dataset.json
var embedded []byte

type ItemStack struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type dataset struct {
	GameVersion string                 `json:"game_version"`
	Qualities   []string               `json:"qualities"`
	Items       map[string]bool        `json:"items"`
	Entities    map[string][]ItemStack `json:"entities"`
	Tiles       map[string]ItemStack   `json:"tiles"`
}

type Catalog struct {
	ds          dataset
	qualityRank map[string]int
}

func Load() (*Catalog, error) { return LoadFrom(embedded) }

func LoadFrom(data []byte) (*Catalog, error) {
	var ds dataset
	if err := json.Unmarshal(data, &ds); err != nil {
		return nil, fmt.Errorf("dataset: %w", err)
	}
	rank := make(map[string]int, len(ds.Qualities))
	for i, q := range ds.Qualities {
		rank[q] = i
	}
	return &Catalog{ds: ds, qualityRank: rank}, nil
}

func (c *Catalog) ItemsToPlace(entity string) ([]ItemStack, bool) {
	s, ok := c.ds.Entities[entity]
	return s, ok
}

func (c *Catalog) TileItem(tile string) (ItemStack, bool) {
	s, ok := c.ds.Tiles[tile]
	return s, ok
}

func (c *Catalog) IsItem(name string) bool { return c.ds.Items[name] }

// IsQuality reports whether name is a quality defined by the game data.
func (c *Catalog) IsQuality(name string) bool {
	_, ok := c.qualityRank[name]
	return ok
}

// QualityRank orders qualities for deterministic sorting. The empty string
// means "normal" (blueprints omit quality for normal); unknown names sort
// after all known qualities.
func (c *Catalog) QualityRank(name string) int {
	if name == "" {
		return 0
	}
	if r, ok := c.qualityRank[name]; ok {
		return r
	}
	return len(c.ds.Qualities)
}
