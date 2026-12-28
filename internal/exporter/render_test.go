package exporter

import (
	"bytes"
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"

	"bentonroberts.com/factorio/mcp/internal/domain"
)

var update = flag.Bool("update", false, "rewrite testdata/metrics.golden")

func ptr(f float64) *float64 { return &f }

// sample mirrors contract/fixtures/get_stats/ok.json.
func sample() *domain.Stats {
	return &domain.Stats{
		Tick: 3600, PlayersOnline: 2, RocketsLaunched: 1,
		Research: domain.StatsResearch{Current: "automation", Progress: 0.5, Researched: 3},
		Surfaces: []domain.SurfaceStats{
			{Name: "platform-1", Platform: true, PlatformName: `Ship "A"`,
				Items: []domain.ItemFlow{{Name: "iron-plate", Quality: "normal", Produced: 5}}},
			{Name: "nauvis", Evolution: ptr(0.25),
				Items: []domain.ItemFlow{
					{Name: "copper-plate", Quality: "normal", Produced: 30},
					{Name: "iron-plate", Quality: "normal", Produced: 60, Consumed: 20},
					{Name: "iron-plate", Quality: "rare", Produced: 2}},
				Fluids:    []domain.Flow{{Name: "water", Produced: 1200, Consumed: 1000}},
				Pollution: []domain.PollutionFlow{{Source: "boiler", Emitted: 30}, {Source: "tree", Absorbed: 12}},
				Kills:     map[string]float64{"small-biter": 4},
				Built:     map[string]float64{"stone-furnace": 10}},
		},
		Power: []domain.NetworkPower{{Surface: "nauvis", NetworkID: 7,
			ProductionW: map[string]float64{"steam-engine": 120000}, ConsumptionW: map[string]float64{"assembling-machine-1": 90000}, AccumulatorCharge: ptr(0.5)}},
	}
}

func render(t *testing.T, s *domain.Stats, h Health, o Options) string {
	t.Helper()
	var b bytes.Buffer
	if err := Render(&b, s, h, o); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRenderGolden(t *testing.T) {
	got := render(t, sample(), Health{Up: true, PollSeconds: 0.05}, Options{Platforms: "grouped"})
	const path = "testdata/metrics.golden"
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s (rerun with -update)\n%s", path, got)
	}
}

func TestPlatformsEach(t *testing.T) {
	s := sample()
	s.Surfaces[0].PlatformName = "Ship \"A\" \\ x\ny"
	got := render(t, s, Health{Up: true}, Options{Platforms: "each"})
	want := `factorio_platform_info{surface="platform-1",platform="Ship \"A\" \\ x\ny"} 1` + "\n"
	if !strings.Contains(got, `factorio_item_produced_total{surface="platform-1",item="iron-plate",quality="normal"} 5`+"\n") {
		t.Errorf("platform series missing in\n%s", got)
	}
	if !strings.Contains(got, want) {
		t.Errorf("missing escaped series %q in\n%s", want, got)
	}
}

func TestPlatformsGrouped(t *testing.T) {
	s := sample()
	s.Surfaces = append(s.Surfaces, domain.SurfaceStats{Name: "Ship B", Platform: true, Evolution: ptr(0.9),
		Items: []domain.ItemFlow{{Name: "iron-plate", Quality: "normal", Produced: 7}}})
	got := render(t, s, Health{Up: true}, Options{Platforms: "grouped"})
	if !strings.Contains(got, `factorio_item_produced_total{surface="platforms",item="iron-plate",quality="normal"} 12`+"\n") {
		t.Errorf("platforms not summed:\n%s", got)
	}
	if strings.Contains(got, `factorio_evolution_factor{surface="platforms"}`) || strings.Contains(got, "Ship") || strings.Contains(got, "platform-") {
		t.Errorf("platform evolution or name leaked:\n%s", got)
	}
}

func TestPlatformsOff(t *testing.T) {
	got := render(t, sample(), Health{Up: true}, Options{Platforms: "off"})
	if strings.Contains(got, "Ship") || strings.Contains(got, "platform") {
		t.Errorf("platform series present:\n%s", got)
	}
}

var labelledZero = regexp.MustCompile(`(?m)^factorio_\w+\{[^}]*\} 0$`)

func TestSkipsZeroSeries(t *testing.T) {
	got := render(t, sample(), Health{Up: true}, Options{Platforms: "each"})
	if m := labelledZero.FindAllString(got, -1); m != nil {
		t.Errorf("zero series exported: %q", m)
	}
}

func TestItemAllowlist(t *testing.T) {
	got := render(t, sample(), Health{Up: true}, Options{Platforms: "grouped", Items: map[string]bool{"iron-plate": true}})
	if strings.Contains(got, "copper-plate") || !strings.Contains(got, "iron-plate") {
		t.Errorf("allowlist not applied:\n%s", got)
	}
}

func TestCounterDecreaseExportedAsIs(t *testing.T) {
	s := sample()
	render(t, s, Health{Up: true}, Options{Platforms: "grouped"})
	s.Surfaces[1].Items[1].Produced = 40
	got := render(t, s, Health{Up: true}, Options{Platforms: "grouped"})
	if !strings.Contains(got, `factorio_item_produced_total{surface="nauvis",item="iron-plate",quality="normal"} 40`+"\n") {
		t.Errorf("decrease not exported as-is:\n%s", got)
	}
}

func TestNilSnapshot(t *testing.T) {
	got := render(t, nil, Health{Errors: 3}, Options{Platforms: "grouped"})
	var names []string
	for _, l := range strings.Split(strings.TrimSpace(got), "\n") {
		if !strings.HasPrefix(l, "#") {
			names = append(names, l)
		}
	}
	want := []string{"factorio_poll_duration_seconds 0", "factorio_poll_errors_total 3", "factorio_up 0"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", names, want)
	}
}

func TestEmptyAccumulatorsExported(t *testing.T) {
	s := sample()
	s.Power[0].AccumulatorCharge = ptr(0)
	got := render(t, s, Health{Up: true}, Options{Platforms: "grouped"})
	if !strings.Contains(got, `factorio_accumulator_charge_ratio{surface="nauvis",network="7"} 0`+"\n") {
		t.Errorf("empty accumulators skipped:\n%s", got)
	}
}
