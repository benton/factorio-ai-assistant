package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/chat"
	"bentonroberts.com/factorio/mcp/internal/domain"
)

// wbGame serves one exported blueprint and records cursor puts.
type wbGame struct {
	domain.GamePort
	export    string
	gotRef    *domain.LibraryRef
	gotPlayer domain.PlayerIndex
	gotString string
}

func (g *wbGame) ExportBlueprint(_ context.Context, p domain.PlayerIndex, ref *domain.LibraryRef) (domain.BlueprintExport, error) {
	g.gotPlayer, g.gotRef = p, ref
	out := domain.BlueprintExport{BlueprintString: g.export}
	if ref != nil {
		out.Source = &domain.LibrarySource{Path: ref.Path, Names: []string{"Gleba"}, Checksum: "abcd"}
	}
	return out, nil
}

func (g *wbGame) PutStringInCursor(_ context.Context, _ domain.PlayerIndex, s string) (int, error) {
	g.gotString = s
	return 1, nil
}

func gleba(t *testing.T) string {
	b, err := os.ReadFile("testdata/gleba.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func callJSON(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("%s: %v", name, res.Content[0].(*mcp.TextContent).Text)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out map[string]any
	json.Unmarshal(b, &out)
	return out
}

func callErr(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error()
	}
	if !res.IsError {
		t.Fatalf("%s: want an error", name)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func TestWorkbenchFlow(t *testing.T) {
	g := &wbGame{export: gleba(t)}
	cs := connect(t, g)
	open := callJSON(t, cs, "open_blueprint", map[string]any{"player_index": 1, "library_path": "11/16"})
	h := open["handle"].(string)
	if h != "b1" || g.gotRef == nil || g.gotRef.Path != "11/16" {
		t.Fatalf("open %v ref %+v", open, g.gotRef)
	}
	if open["summary"].(map[string]any)["entities"].(float64) != 294 {
		t.Errorf("summary %v", open["summary"])
	}
	q := callJSON(t, cs, "query_blueprint", map[string]any{"handle": h, "select": map[string]any{"numbers": []int{217}}})
	rows := q["rows"].([]any)
	if len(rows) != 1 || !strings.HasPrefix(rows[0].(map[string]any)["settings"].(string), "decider: nutrients[green] > 50") {
		t.Fatalf("query %v", q)
	}
	ed := callJSON(t, cs, "edit_blueprint", map[string]any{"handle": h, "ops": []any{
		map[string]any{"op": "replace_signal", "from": "nutrients", "to": "spoilage"},
		map[string]any{"op": "set_meta", "label": "Spoilage test"},
	}})
	h2 := ed["handle"].(string)
	if h2 != "b2" || ed["diff"].(map[string]any)["changed"].(float64) < 3 {
		t.Fatalf("edit %v", ed)
	}
	old := callJSON(t, cs, "query_blueprint", map[string]any{"handle": h, "select": map[string]any{"numbers": []int{217}}})
	if !strings.Contains(old["rows"].([]any)[0].(map[string]any)["settings"].(string), "nutrients") {
		t.Error("edit changed the source handle")
	}
	callJSON(t, cs, "use_blueprint", map[string]any{"player_index": 2, "handle": h2, "action": "cursor"})
	if !strings.HasPrefix(g.gotString, "0") {
		t.Fatalf("cursor got %q", g.gotString)
	}
	ex := callJSON(t, cs, "export_blueprint", map[string]any{"handle": h2})
	if ex["blueprint_string"] != g.gotString {
		t.Error("export differs from what went into the cursor")
	}
	if msg := callErr(t, cs, "query_blueprint", map[string]any{"handle": "b99"}); !strings.Contains(msg, "unknown handle b99; open it again") {
		t.Errorf("unknown handle: %s", msg)
	}
}

func TestOpenFromCursorAndNew(t *testing.T) {
	g := &wbGame{export: gleba(t)}
	cs := connect(t, g)
	open := callJSON(t, cs, "open_blueprint", map[string]any{"player_index": 3, "cursor": true})
	if g.gotRef != nil || g.gotPlayer != 3 || !strings.Contains(open["source"].(string), "cursor") {
		t.Fatalf("cursor open %v", open)
	}
	callErr(t, cs, "open_blueprint", map[string]any{"player_index": 1, "cursor": true, "library_path": "1"})
	nb := callJSON(t, cs, "new_blueprint", map[string]any{"label": "Pulse", "entities": []any{
		map[string]any{"name": "constant-combinator", "position": map[string]any{"x": 0.5, "y": 0.5},
			"settings": map[string]any{"sections": []any{map[string]any{"filters": []any{map[string]any{"name": "iron-plate", "count": 1}}}}}},
		map[string]any{"name": "small-lamp", "position": map[string]any{"x": 1.5, "y": 0.5}},
	}, "wires": []any{map[string]any{"a": 1, "b": 2, "color": "red"}}})
	if nb["summary"].(map[string]any)["entities"].(float64) != 2 {
		t.Fatalf("new %v", nb)
	}
}

func TestOpenBookListsChildren(t *testing.T) {
	b, err := os.ReadFile("testdata/book.txt")
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, &wbGame{export: strings.TrimSpace(string(b))})
	open := callJSON(t, cs, "open_blueprint", map[string]any{"player_index": 1, "cursor": true})
	kids := open["book"].(map[string]any)["children"].([]any)
	if len(kids) == 0 {
		t.Fatalf("book %v", open)
	}
	child := callJSON(t, cs, "open_blueprint", map[string]any{"handle": open["handle"], "child": kids[0].(map[string]any)["path"]})
	if child["summary"] == nil {
		t.Errorf("child %v", child)
	}
	if msg := callErr(t, cs, "edit_blueprint", map[string]any{"handle": open["handle"], "ops": []any{map[string]any{"op": "translate", "dx": 1}}}); !strings.Contains(msg, "book") {
		t.Errorf("edit on a book: %s", msg)
	}
}

type placeGame struct {
	wbGame
	gotOrigin domain.Position
	placed    bool
}

func (g *placeGame) DryRunString(_ context.Context, _ domain.PlayerIndex, s string, o domain.Position) (domain.DryRunReport, error) {
	g.gotString, g.gotOrigin = s, o
	n := 294
	return domain.DryRunReport{Total: &n, PlaceableCount: &n, MissingItems: map[string]int{}}, nil
}

func (g *placeGame) PlaceString(_ context.Context, _ domain.PlayerIndex, s string, o domain.Position, _ domain.Direction) (domain.Placement, error) {
	g.gotString, g.gotOrigin, g.placed = s, o, true
	return domain.Placement{PlacementID: 7, GhostCount: 294}, nil
}

func TestUseDryRunAndPlaceNeedPermission(t *testing.T) {
	g := &placeGame{wbGame: wbGame{export: gleba(t)}}
	cs := connectOpts(t, g, Options{MayAct: func(p domain.PlayerIndex) bool { return p == 1 }})
	h := callJSON(t, cs, "open_blueprint", map[string]any{"player_index": 1, "library_path": "11/16"})["handle"]
	dr := callJSON(t, cs, "use_blueprint", map[string]any{"player_index": 2, "handle": h, "action": "dry_run", "origin": map[string]any{"x": 5, "y": 6}})
	if dr["dry_run"].(map[string]any)["placeable_count"].(float64) != 294 || g.gotOrigin != (domain.Position{X: 5, Y: 6}) {
		t.Fatalf("dry run %v", dr)
	}
	if msg := callErr(t, cs, "use_blueprint", map[string]any{"player_index": 2, "handle": h, "action": "place"}); !strings.Contains(msg, "not_allowed") || g.placed {
		t.Fatalf("player 2 placed: %s", msg)
	}
	pl := callJSON(t, cs, "use_blueprint", map[string]any{"player_index": 1, "handle": h, "action": "place"})
	if !g.placed || pl["placement"].(map[string]any)["ghost_count"].(float64) != 294 {
		t.Fatalf("place %v", pl)
	}
}

func TestCursorOpenOnlyForRequester(t *testing.T) {
	g := &wbGame{export: gleba(t)}
	cs := connectOpts(t, g, Options{Requester: func(p domain.PlayerIndex) (chat.Requester, bool) { return chat.Requester{}, p == 1 }})
	if msg := callErr(t, cs, "open_blueprint", map[string]any{"player_index": 2, "cursor": true}); !strings.Contains(msg, "not_allowed") {
		t.Errorf("player 2's cursor opened: %s", msg)
	}
	callJSON(t, cs, "open_blueprint", map[string]any{"player_index": 1, "cursor": true})
	callJSON(t, cs, "open_blueprint", map[string]any{"player_index": 2, "library_path": "1"})
}
