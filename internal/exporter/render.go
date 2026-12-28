// Package exporter turns get_stats snapshots into Prometheus metrics.
package exporter

import (
	"bufio"
	"io"
	"sort"
	"strconv"
	"strings"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

// Options shape what Render exports.
type Options struct {
	Platforms string          // each | grouped (default) | off
	Items     map[string]bool // item allowlist; nil exports every item
}

// Health describes the exporter's last poll.
type Health struct {
	Up          bool
	PollSeconds float64
	Errors      int64
}

type meta struct{ typ, help string }

var families = map[string]meta{
	"factorio_item_produced_total":      {"counter", "Items produced (game total)."},
	"factorio_item_consumed_total":      {"counter", "Items consumed (game total)."},
	"factorio_fluid_produced_total":     {"counter", "Fluid produced (game total)."},
	"factorio_fluid_consumed_total":     {"counter", "Fluid consumed (game total)."},
	"factorio_pollution_emitted_total":  {"counter", "Pollution emitted by source (game total)."},
	"factorio_pollution_absorbed_total": {"counter", "Pollution absorbed by source (game total)."},
	"factorio_kills_total":              {"counter", "Entities killed by the player force (game total)."},
	"factorio_entities_built_total":     {"counter", "Entities built by the player force (game total)."},
	"factorio_rockets_launched_total":   {"counter", "Rockets launched."},
	"factorio_power_production_watts":   {"gauge", "Electric production by entity, one-minute average."},
	"factorio_power_consumption_watts":  {"gauge", "Electric consumption by entity, one-minute average."},
	"factorio_research_progress":        {"gauge", "Progress of the current research, 0 to 1."},
	"factorio_technologies_researched":  {"gauge", "Technologies researched."},
	"factorio_evolution_factor":         {"gauge", "Enemy evolution factor."},
	"factorio_players_online":           {"gauge", "Connected players."},
	"factorio_game_tick":                {"gauge", "Game tick of the snapshot."},
	"factorio_accumulator_charge_ratio": {"gauge", "Stored energy over capacity of a network's accumulators, 0 to 1."},
	"factorio_platform_info":            {"gauge", "Maps a platform's surface name to the name players gave it (each mode)."},
	"factorio_up":                       {"gauge", "1 if the last poll of the game succeeded."},
	"factorio_poll_duration_seconds":    {"gauge", "Duration of the last poll."},
	"factorio_poll_errors_total":        {"counter", "Failed polls since the exporter started."},
}

// keepZero lists labelled families whose 0 is a signal, not an idle series.
var keepZero = map[string]bool{"factorio_accumulator_charge_ratio": true}

// set maps family name -> label string -> value; same labels are summed.
type set map[string]map[string]float64

func (s set) add(name string, v float64, kv ...string) {
	if s[name] == nil {
		s[name] = map[string]float64{}
	}
	var b strings.Builder
	for i := 0; i < len(kv); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(kv[i])
		b.WriteString(`="`)
		b.WriteString(escape(kv[i+1]))
		b.WriteByte('"')
	}
	s[name][b.String()] += v
}

var escaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func escape(s string) string { return escaper.Replace(s) }

// surface returns the label a surface's series carry, or false to drop them.
func surface(name string, platform bool, mode string) (string, bool) {
	if !platform {
		return name, true
	}
	switch mode {
	case "each":
		return name, true
	case "off":
		return "", false
	}
	return "platforms", true
}

// Render writes s (nil before the first good poll) and h in the Prometheus
// text exposition format. Labelled series with value 0 are skipped.
func Render(w io.Writer, s *domain.Stats, h Health, o Options) error {
	m := set{}
	up := 0.0
	if h.Up {
		up = 1
	}
	m.add("factorio_up", up)
	m.add("factorio_poll_duration_seconds", h.PollSeconds)
	m.add("factorio_poll_errors_total", float64(h.Errors))
	if s != nil {
		addStats(m, s, o)
	}
	bw := bufio.NewWriter(w)
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		keys := make([]string, 0, len(m[n]))
		for k, v := range m[n] {
			if k == "" || v != 0 || keepZero[n] {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			continue
		}
		sort.Strings(keys)
		f := families[n]
		bw.WriteString("# HELP " + n + " " + f.help + "\n# TYPE " + n + " " + f.typ + "\n")
		for _, k := range keys {
			bw.WriteString(n)
			if k != "" {
				bw.WriteString("{" + k + "}")
			}
			bw.WriteString(" " + strconv.FormatFloat(m[n][k], 'g', -1, 64) + "\n")
		}
	}
	return bw.Flush()
}

func addStats(m set, s *domain.Stats, o Options) {
	m.add("factorio_game_tick", float64(s.Tick))
	m.add("factorio_players_online", float64(s.PlayersOnline))
	m.add("factorio_rockets_launched_total", float64(s.RocketsLaunched))
	m.add("factorio_technologies_researched", float64(s.Research.Researched))
	if s.Research.Current != "" {
		m.add("factorio_research_progress", s.Research.Progress, "tech", s.Research.Current)
	}
	platform := map[string]bool{}
	for _, x := range s.Surfaces {
		platform[x.Name] = x.Platform
		sl, ok := surface(x.Name, x.Platform, o.Platforms)
		if !ok {
			continue
		}
		if x.Platform && o.Platforms == "each" && x.PlatformName != "" {
			m.add("factorio_platform_info", 1, "surface", sl, "platform", x.PlatformName)
		}
		if x.Evolution != nil && !x.Platform {
			m.add("factorio_evolution_factor", *x.Evolution, "surface", sl)
		}
		for _, f := range x.Items {
			if o.Items != nil && !o.Items[f.Name] {
				continue
			}
			m.add("factorio_item_produced_total", f.Produced, "surface", sl, "item", f.Name, "quality", f.Quality)
			m.add("factorio_item_consumed_total", f.Consumed, "surface", sl, "item", f.Name, "quality", f.Quality)
		}
		for _, f := range x.Fluids {
			m.add("factorio_fluid_produced_total", f.Produced, "surface", sl, "fluid", f.Name)
			m.add("factorio_fluid_consumed_total", f.Consumed, "surface", sl, "fluid", f.Name)
		}
		for _, f := range x.Pollution {
			m.add("factorio_pollution_emitted_total", f.Emitted, "surface", sl, "source", f.Source)
			m.add("factorio_pollution_absorbed_total", f.Absorbed, "surface", sl, "source", f.Source)
		}
		for e, n := range x.Kills {
			m.add("factorio_kills_total", n, "surface", sl, "entity", e)
		}
		for e, n := range x.Built {
			m.add("factorio_entities_built_total", n, "surface", sl, "entity", e)
		}
	}
	for _, p := range s.Power {
		sl, ok := surface(p.Surface, platform[p.Surface], o.Platforms)
		if !ok {
			continue
		}
		net := strconv.Itoa(p.NetworkID)
		if p.AccumulatorCharge != nil {
			m.add("factorio_accumulator_charge_ratio", *p.AccumulatorCharge, "surface", sl, "network", net)
		}
		for e, w := range p.ProductionW {
			m.add("factorio_power_production_watts", w, "surface", sl, "network", net, "entity", e)
		}
		for e, w := range p.ConsumptionW {
			m.add("factorio_power_consumption_watts", w, "surface", sl, "network", net, "entity", e)
		}
	}
}
