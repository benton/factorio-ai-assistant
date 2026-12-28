package domain

// Version says what the bot runs on. Server is factorio-mcp's release; the
// rest comes from the game. When the game is unreachable Game, Mod and
// SpaceAge are absent and Error says why.
type Version struct {
	Server   string `json:"server,omitempty" jsonschema:"factorio-mcp release version"`
	Game     string `json:"game,omitempty" jsonschema:"Factorio version"`
	Mod      string `json:"mod,omitempty" jsonschema:"version of the in-game bridge (mod or embedded soft-mod)"`
	SpaceAge *bool  `json:"space_age,omitempty" jsonschema:"true when the Space Age mod is active"`
	Error    string `json:"error,omitempty" jsonschema:"why the game could not be asked; server is still valid"`
}

// Stats is one snapshot of the player force's statistics, as get_stats returns
// it. Flow values are cumulative game totals; power is current watts.
type Stats struct {
	Tick            int64          `json:"tick"`
	PlayersOnline   int            `json:"players_online"`
	RocketsLaunched int64          `json:"rockets_launched"`
	Research        StatsResearch  `json:"research"`
	Surfaces        []SurfaceStats `json:"surfaces"`
	Power           []NetworkPower `json:"power"`
}

// StatsResearch is the force's research state.
type StatsResearch struct {
	Current    string  `json:"current,omitempty"`
	Progress   float64 `json:"progress"`
	Researched int     `json:"researched"`
}

// SurfaceStats holds one surface's cumulative statistics.
type SurfaceStats struct {
	Name     string `json:"name"`
	Platform bool   `json:"platform"`
	// PlatformName is the name players gave a space platform; Name is then
	// the surface's internal name (platform-<n>).
	PlatformName string             `json:"platform_name,omitempty"`
	Evolution    *float64           `json:"evolution,omitempty"`
	Items        []ItemFlow         `json:"items"`
	Fluids       []Flow             `json:"fluids"`
	Pollution    []PollutionFlow    `json:"pollution"`
	Kills        map[string]float64 `json:"kills"`
	Built        map[string]float64 `json:"built"`
}

// ItemFlow is an item's produced and consumed totals at one quality.
type ItemFlow struct {
	Name     string  `json:"name"`
	Quality  string  `json:"quality"`
	Produced float64 `json:"produced"`
	Consumed float64 `json:"consumed"`
}

// Flow is a fluid's produced and consumed totals.
type Flow struct {
	Name     string  `json:"name"`
	Produced float64 `json:"produced"`
	Consumed float64 `json:"consumed"`
}

// PollutionFlow is pollution emitted or absorbed by one source.
type PollutionFlow struct {
	Source   string  `json:"source"`
	Emitted  float64 `json:"emitted"`
	Absorbed float64 `json:"absorbed"`
}

// NetworkPower is one electric network's current production and consumption
// in watts, by entity.
type NetworkPower struct {
	Surface      string             `json:"surface"`
	NetworkID    int                `json:"network_id"`
	ProductionW  map[string]float64 `json:"production_w"`
	ConsumptionW map[string]float64 `json:"consumption_w"`
	// AccumulatorCharge is stored / capacity of the network's accumulators,
	// nil when it has none. 0 with flat consumption is a brownout.
	AccumulatorCharge *float64 `json:"accumulator_charge,omitempty"`
}
