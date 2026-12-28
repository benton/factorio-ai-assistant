package domain

import (
	"encoding/json"
	"errors"
	"fmt"

	"bentonroberts.com/factorio/tools/v2/blueprint"
)

// GameVersion2_1 is Factorio 2.1.0.0 packed as a blueprint version: four uint16s.
const GameVersion2_1 uint64 = 2<<48 | 1<<32

// Blueprint is a design: entities relative to an origin.
type Blueprint struct {
	Label    string   `json:"label,omitempty"`
	Entities []Entity `json:"entities"`
}

// MaxEntities caps a design; the mod enforces the same limit on placement.
const MaxEntities = 5000

// Validate checks the design before it is sent anywhere.
func (b Blueprint) Validate() error {
	if len(b.Entities) == 0 {
		return errors.New("blueprint has no entities")
	}
	if len(b.Entities) > MaxEntities {
		return fmt.Errorf("blueprint has %d entities, max %d", len(b.Entities), MaxEntities)
	}
	for i, e := range b.Entities {
		if e.Name == "" {
			return fmt.Errorf("entities[%d]: name is required", i)
		}
		if !e.Direction.Valid() {
			return fmt.Errorf("entities[%d]: direction %d is not 0..15", i, e.Direction)
		}
	}
	return nil
}

type bpEntity struct {
	EntityNumber int       `json:"entity_number"`
	Name         string    `json:"name"`
	Position     Position  `json:"position"`
	Direction    Direction `json:"direction,omitempty"`
}

type bpBody struct {
	Item     string     `json:"item"`
	Label    string     `json:"label,omitempty"`
	Entities []bpEntity `json:"entities"`
	Version  uint64     `json:"version"`
}

type bpEnvelope struct {
	Blueprint bpBody `json:"blueprint"`
}

// Encode produces an exchange string: "0" + base64(zlib(JSON)).
func (b Blueprint) Encode() (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	body := bpBody{Item: "blueprint", Label: b.Label, Version: GameVersion2_1}
	for i, e := range b.Entities {
		body.Entities = append(body.Entities, bpEntity{EntityNumber: i + 1, Name: e.Name, Position: e.Position, Direction: e.Direction})
	}
	js, err := json.Marshal(bpEnvelope{Blueprint: body})
	if err != nil {
		return "", err
	}
	return blueprint.EncodeRaw(js)
}

// DecodeBlueprint parses an exchange string holding a single blueprint.
func DecodeBlueprint(s string) (Blueprint, error) {
	if len(s) < 2 || s[0] != '0' {
		return Blueprint{}, errors.New("exchange string must start with version byte 0")
	}
	js, err := blueprint.DecodeRaw(s)
	if err != nil {
		return Blueprint{}, err
	}
	var env bpEnvelope
	if err := json.Unmarshal(js, &env); err != nil {
		return Blueprint{}, fmt.Errorf("json: %w", err)
	}
	if env.Blueprint.Item != "blueprint" {
		return Blueprint{}, errors.New("not a single blueprint")
	}
	bp := Blueprint{Label: env.Blueprint.Label}
	for _, e := range env.Blueprint.Entities {
		bp.Entities = append(bp.Entities, Entity{Name: e.Name, Position: e.Position, Direction: e.Direction})
	}
	return bp, nil
}
