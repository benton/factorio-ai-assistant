package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"

	"bentonroberts.com/factorio/tools/v2/blueprint"
)

// TestSettingsDescribeMatchesGo holds the mod's settings.describe to the Go
// library's blueprint.Describe on every entity of real blueprints.
func TestSettingsDescribeMatchesGo(t *testing.T) {
	L := lua.NewState()
	defer L.Close()
	installHelpers(L)
	mod := filepath.Join(Dir(), "..", "mod", "factorio_mcp")
	if err := L.DoString(fmt.Sprintf("package.path = %q; S = require('fmcp.settings')", mod+"/?.lua")); err != nil {
		t.Fatal(err)
	}
	var bps []*blueprint.Blueprint
	var walk func(*blueprint.Book)
	walk = func(b *blueprint.Book) {
		for _, c := range b.Blueprints {
			if c.Blueprint != nil {
				bps = append(bps, c.Blueprint)
			}
			if c.Book != nil {
				walk(c.Book)
			}
		}
	}
	for _, f := range []string{"gleba.txt", "book.txt"} {
		b, err := os.ReadFile(filepath.Join(Dir(), "..", "internal", "mcpserver", "testdata", f))
		if err != nil {
			t.Fatal(err)
		}
		env, err := blueprint.Decode(strings.TrimSpace(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		if env.Blueprint != nil {
			bps = append(bps, env.Blueprint)
		} else {
			walk(env.Book)
		}
	}
	checked := 0
	for _, bp := range bps {
		for i := range bp.Entities {
			e := &bp.Entities[i]
			want := blueprint.Describe(e)
			js, _ := json.Marshal(e)
			if err := L.DoString(fmt.Sprintf("R = S.describe(helpers.json_to_table(%q))", js)); err != nil {
				t.Fatalf("#%d %s: %v", e.EntityNumber, e.Name, err)
			}
			if got := L.GetGlobal("R").String(); got != want {
				t.Errorf("%s #%d %s:\n lua %q\n  go %q", bp.Label, e.EntityNumber, e.Name, got, want)
			}
			if want != "" {
				checked++
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d entities with settings checked", checked)
	}
}
