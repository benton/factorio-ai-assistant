package mcpserver

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/domain"
	"bentonroberts.com/factorio/mcp/internal/workbench"
	"bentonroberts.com/factorio/tools/v2/blueprint"
	"bentonroberts.com/factorio/tools/v2/gamedata"
)

// maxBlueprintString caps strings sent to the game, as the mod caps exports.
const maxBlueprintString = 1 << 20

type OpenInput struct {
	PlayerIndex      domain.PlayerIndex `json:"player_index,omitempty" jsonschema:"the player who asked; required for library_path, fetched and cursor"`
	LibraryPath      domain.LibraryPath `json:"library_path,omitempty" jsonschema:"a Game library blueprint or book by path"`
	ExpectedChecksum string             `json:"expected_checksum,omitempty" jsonschema:"fail with record_changed if the library record changed"`
	Fetched          string             `json:"fetched,omitempty" jsonschema:"a blueprint handle from fetch_url (f1, f2, ...)"`
	Cursor           bool               `json:"cursor,omitempty" jsonschema:"open the blueprint in the player's cursor"`
	Handle           string             `json:"handle,omitempty" jsonschema:"a book handle, with child"`
	Child            string             `json:"child,omitempty" jsonschema:"child path in the book handle, as its listing shows (e.g. 2 or 3/1)"`
}

type BookEntry struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Label    string `json:"label,omitempty"`
	Entities int    `json:"entities,omitempty"`
}

type BookListing struct {
	Label     string      `json:"label,omitempty"`
	Children  []BookEntry `json:"children"`
	Truncated bool        `json:"truncated,omitempty"`
}

type OpenOutput struct {
	Handle      string             `json:"handle"`
	Source      string             `json:"source"`
	Description string             `json:"description,omitempty"`
	Summary     *blueprint.Summary `json:"summary,omitempty"`
	Book        *BookListing       `json:"book,omitempty"`
}

type HandleInput struct {
	Handle string `json:"handle" jsonschema:"a blueprint handle (b1, b2, ...) from open_blueprint, edit_blueprint or new_blueprint"`
}

type QueryInput struct {
	HandleInput
	Select blueprint.Select `json:"select,omitzero" jsonschema:"filters, all must match: numbers, names (globs like *-inserter), area {min,max}, recipe, signal; empty selects all"`
	Limit  int              `json:"limit,omitempty" jsonschema:"rows per page, default 50, max 200"`
	Offset int              `json:"offset,omitempty"`
}

type QueryOutput struct {
	Rows  []blueprint.Row `json:"rows"`
	Total int             `json:"total"`
}

type EditInput struct {
	HandleInput
	Ops []blueprint.Op `json:"ops" jsonschema:"edits applied in order to a copy; the source handle is unchanged"`
}

type EditOutput struct {
	Handle string         `json:"handle"`
	Diff   blueprint.Diff `json:"diff"`
}

type NewOutput struct {
	Handle  string            `json:"handle"`
	Summary blueprint.Summary `json:"summary"`
}

type UseInput struct {
	PlayerInput
	HandleInput
	Action    string           `json:"action" jsonschema:"cursor (the player places it), dry_run (placeable at origin? missing items?) or place (ghosts for their bots, after dry_run and the player's go-ahead)"`
	Origin    domain.Position  `json:"origin,omitzero" jsonschema:"dry_run and place: map tile that blueprint position (0,0) maps to; fractions are floored"`
	Direction domain.Direction `json:"direction,omitempty" jsonschema:"place: rotate clockwise by 0, 4, 8 or 12"`
}

type UseOutput struct {
	EntityCount int                  `json:"entity_count,omitempty"`
	DryRun      *domain.DryRunReport `json:"dry_run,omitempty"`
	Placement   *domain.Placement    `json:"placement,omitempty"`
}

type ExportOutput struct {
	BlueprintString string `json:"blueprint_string"`
}

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrBadRequest, fmt.Sprintf(format, a...))
}

func getHandle(st *workbench.Store, id string) (*blueprint.Envelope, workbench.Meta, error) {
	env, m, ok := st.Get(id)
	if !ok {
		return nil, m, bad("unknown handle %s; open it again", id)
	}
	return env, m, nil
}

// single returns the blueprint of a handle, refusing books.
func single(st *workbench.Store, id string) (*blueprint.Blueprint, error) {
	env, _, err := getHandle(st, id)
	if err != nil {
		return nil, err
	}
	if env.Blueprint == nil {
		return nil, bad("%s is a book; open a child with open_blueprint {handle, child}", id)
	}
	return env.Blueprint, nil
}

// children lists a book's contents depth first, 1-based by index order.
func children(b *blueprint.Book, prefix string, out *[]BookEntry, limit int) bool {
	kids := append([]blueprint.BookChild(nil), b.Blueprints...)
	sort.SliceStable(kids, func(i, j int) bool { return kids[i].Index < kids[j].Index })
	for i, c := range kids {
		if len(*out) >= limit {
			return true
		}
		p := prefix + strconv.Itoa(i+1)
		switch {
		case c.Blueprint != nil:
			*out = append(*out, BookEntry{Path: p, Kind: "blueprint", Label: c.Blueprint.Label, Entities: len(c.Blueprint.Entities)})
		case c.Book != nil:
			*out = append(*out, BookEntry{Path: p, Kind: "book", Label: c.Book.Label})
			if children(c.Book, p+"/", out, limit) {
				return true
			}
		}
	}
	return false
}

func child(b *blueprint.Book, path string) (*blueprint.Envelope, error) {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		kids := append([]blueprint.BookChild(nil), b.Blueprints...)
		sort.SliceStable(kids, func(i, j int) bool { return kids[i].Index < kids[j].Index })
		if err != nil || n < 1 || n > len(kids) {
			return nil, bad("no child %s", path)
		}
		c := kids[n-1]
		if i == len(parts)-1 {
			return &blueprint.Envelope{Blueprint: c.Blueprint, Book: c.Book}, nil
		}
		if c.Book == nil {
			return nil, bad("child %s is not a book", strings.Join(parts[:i+1], "/"))
		}
		b = c.Book
	}
	return nil, bad("no child %s", path)
}

func opened(st *workbench.Store, env *blueprint.Envelope, m workbench.Meta) OpenOutput {
	out := OpenOutput{Handle: st.Put(env, m), Source: m.Source}
	if env.Blueprint != nil {
		s := blueprint.Summarize(env.Blueprint)
		out.Summary, out.Description = &s, env.Blueprint.Description
		return out
	}
	l := &BookListing{Label: env.Book.Label, Children: []BookEntry{}}
	l.Truncated = children(env.Book, "", &l.Children, 100)
	out.Book = l
	return out
}

// indexFree derives T's input schema without "index" in any required list:
// the library numbers sections and filters itself.
func indexFree[T any]() *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	var walk func(*jsonschema.Schema)
	walk = func(s *jsonschema.Schema) {
		if s == nil {
			return
		}
		s.Required = slices.DeleteFunc(s.Required, func(r string) bool { return r == "index" })
		for _, p := range s.Properties {
			walk(p)
		}
		for _, d := range s.Defs {
			walk(d)
		}
		walk(s.Items)
		walk(s.AdditionalProperties)
		for _, x := range slices.Concat(s.PrefixItems, s.AnyOf, s.OneOf) {
			walk(x)
		}
	}
	walk(s)
	return s
}

func addWorkbenchTools(s *mcp.Server, game domain.GamePort, opts Options) {
	st := workbench.New(64)
	var names blueprint.Names
	if cat, err := gamedata.Load(); err == nil {
		names = cat
	}
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	local := &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: false, OpenWorldHint: boolPtr(false)}

	mcp.AddTool(s, &mcp.Tool{Name: "open_blueprint", Annotations: local,
		Description: "Open a blueprint as a handle (b1, b2, ...) with a summary: from the Game library (library_path), a page fetched with fetch_url (fetched), the player's cursor (cursor), or a child of an opened book (handle + child). " +
			"A book returns its child listing; open a child to work on it. Handles are shared and the least recently used are dropped."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in OpenInput) (*mcp.CallToolResult, OpenOutput, error) {
			n := 0
			for _, given := range []bool{in.LibraryPath != "", in.Fetched != "", in.Cursor, in.Handle != ""} {
				if given {
					n++
				}
			}
			if n != 1 {
				return nil, OpenOutput{}, bad("give exactly one of library_path, fetched, cursor or handle")
			}
			var str, source string
			switch {
			case in.Handle != "":
				env, pm, err := getHandle(st, in.Handle)
				if err != nil {
					return nil, OpenOutput{}, err
				}
				if env.Book == nil || in.Child == "" {
					return nil, OpenOutput{}, bad("handle needs child and must be a book")
				}
				c, err := child(env.Book, in.Child)
				if err != nil {
					return nil, OpenOutput{}, err
				}
				return nil, opened(st, c, workbench.Meta{Source: "child " + in.Child + " of " + in.Handle, Parent: in.Handle, Fetched: pm.Fetched}), nil
			case in.Fetched != "":
				if opts.Fetcher == nil || opts.Requester == nil {
					return nil, OpenOutput{}, bad("fetching is not enabled")
				}
				if _, err := requester(opts, in.PlayerIndex); err != nil {
					return nil, OpenOutput{}, err
				}
				var ok bool
				if str, ok = opts.Fetcher.Blueprint(in.Fetched); !ok {
					return nil, OpenOutput{}, bad("unknown fetched handle %s; fetch the page again", in.Fetched)
				}
				source = "fetched " + in.Fetched
			default:
				// A cursor belongs to its player: in chat mode only the player who just asked may have theirs read.
				if in.Cursor && opts.Requester != nil {
					if _, err := requester(opts, in.PlayerIndex); err != nil {
						return nil, OpenOutput{}, err
					}
				}
				var ref *domain.LibraryRef
				if in.LibraryPath != "" {
					ref = &domain.LibraryRef{Path: in.LibraryPath, ExpectedChecksum: in.ExpectedChecksum}
				}
				ex, err := game.ExportBlueprint(ctx, in.PlayerIndex, ref)
				if err != nil {
					return nil, OpenOutput{}, err
				}
				str, source = ex.BlueprintString, fmt.Sprintf("cursor of player %d", in.PlayerIndex)
				if ex.Source != nil {
					source = fmt.Sprintf("library %s %q (checksum %s)", ex.Source.Path, strings.Join(ex.Source.Names, " / "), ex.Source.Checksum)
				}
			}
			env, err := blueprint.Decode(str)
			if err != nil {
				return nil, OpenOutput{}, fmt.Errorf("%w: %v", domain.ErrInvalidBlueprint, err)
			}
			return nil, opened(st, env, workbench.Meta{Source: source, Fetched: in.Fetched != ""}), nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "query_blueprint", Annotations: read,
		Description: "List entities of a blueprint handle as compact rows: number, name, position, direction, quality, settings in words (recipe, decider/arithmetic logic, constant signals, filters, requests, modules, enable condition) and circuit wires (\"red out→#12 in\"). Paged."},
		func(_ context.Context, _ *mcp.CallToolRequest, in QueryInput) (*mcp.CallToolResult, QueryOutput, error) {
			bp, err := single(st, in.Handle)
			if err != nil {
				return nil, QueryOutput{}, err
			}
			rows := blueprint.Query(bp, in.Select)
			limit := in.Limit
			if limit <= 0 {
				limit = 50
			}
			limit = min(limit, 200)
			out := QueryOutput{Total: len(rows), Rows: []blueprint.Row{}}
			if in.Offset < len(rows) {
				out.Rows = rows[max(in.Offset, 0):min(max(in.Offset, 0)+limit, len(rows))]
			}
			return nil, out, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "edit_blueprint", Annotations: local, InputSchema: indexFree[EditInput](),
		Description: "Derive a NEW blueprint from a handle by ops, applied in order; returns a new handle and a diff, and the source handle stays as it was. " +
			"Ops: set_recipe, set_decider, set_arithmetic, set_constant, set_filters, set_modules (select + settings); wire_add / wire_remove (wire {a, b, color, a_side, b_side}); " +
			"add_entity (entity); move (select, dx, dy); rotate (select, direction 0..15); delete (select); replace_signal (from, to as name or name@quality, optional select); " +
			"set_meta (label, description, icons); translate (dx, dy). Warnings flag names the game may not know."},
		func(_ context.Context, _ *mcp.CallToolRequest, in EditInput) (*mcp.CallToolResult, EditOutput, error) {
			bp, err := single(st, in.Handle)
			if err != nil {
				return nil, EditOutput{}, err
			}
			_, pm, _ := getHandle(st, in.Handle)
			out, d, err := blueprint.Apply(bp, in.Ops, names)
			if err != nil {
				return nil, EditOutput{}, bad("%v", err)
			}
			h := st.Put(&blueprint.Envelope{Blueprint: out}, workbench.Meta{Source: "edit of " + in.Handle, Parent: in.Handle, Fetched: pm.Fetched})
			return nil, EditOutput{Handle: h, Diff: d}, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "new_blueprint", Annotations: local, InputSchema: indexFree[blueprint.BuildSpec](),
		Description: "Build a NEW blueprint with full settings: entities (name, position, direction, quality, settings as edit_blueprint's), numbered from 1 in order; wires between those numbers; tiles; label, icons. Returns a handle and a summary."},
		func(_ context.Context, _ *mcp.CallToolRequest, in blueprint.BuildSpec) (*mcp.CallToolResult, NewOutput, error) {
			bp, err := blueprint.Build(in)
			if err != nil {
				return nil, NewOutput{}, bad("%v", err)
			}
			return nil, NewOutput{Handle: st.Put(&blueprint.Envelope{Blueprint: bp}, workbench.Meta{Source: "new"}), Summary: blueprint.Summarize(bp)}, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "use_blueprint",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
		Description: "Use a blueprint handle in the game. cursor: put it in the player's cursor for them to place (cursor must be empty). dry_run: could each entity be placed by hand at origin, and which items the player lacks. " +
			"place: ghosts for the player's construction bots at origin; run dry_run first and get the player's go-ahead; only admins and allowlisted players; undo with clear_placement."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in UseInput) (*mcp.CallToolResult, UseOutput, error) {
			env, m, err := getHandle(st, in.Handle)
			if err != nil {
				return nil, UseOutput{}, err
			}
			// Same rule as put_in_cursor's fetched option: web content reaches the game only for the player who asked.
			if m.Fetched {
				if opts.Requester == nil {
					return nil, UseOutput{}, bad("fetching is not enabled")
				}
				if _, err := requester(opts, in.PlayerIndex); err != nil {
					return nil, UseOutput{}, err
				}
			}
			str, err := blueprint.Encode(env)
			if err != nil {
				return nil, UseOutput{}, err
			}
			if len(str) > maxBlueprintString {
				return nil, UseOutput{}, fmt.Errorf("%w: blueprint string is %d bytes, more than %d", domain.ErrTooLarge, len(str), maxBlueprintString)
			}
			switch in.Action {
			case "cursor":
				n, err := game.PutStringInCursor(ctx, in.PlayerIndex, str)
				return nil, UseOutput{EntityCount: n}, describe(err)
			case "dry_run", "place":
				if env.Blueprint == nil {
					return nil, UseOutput{}, bad("%s is a book; open a child to %s it", in.Handle, in.Action)
				}
				if in.Action == "dry_run" {
					r, err := game.DryRunString(ctx, in.PlayerIndex, str, in.Origin)
					return nil, UseOutput{DryRun: &r}, err
				}
				if err := mayAct(opts, in.PlayerIndex); err != nil {
					return nil, UseOutput{}, err
				}
				pl, err := game.PlaceString(ctx, in.PlayerIndex, str, in.Origin, in.Direction)
				return nil, UseOutput{Placement: &pl}, err
			}
			return nil, UseOutput{}, bad("action %q is not cursor, dry_run or place", in.Action)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "export_blueprint", Annotations: read,
		Description: "The exchange string of a blueprint handle, for a player who wants to paste it themselves. Only when asked: it is long."},
		func(_ context.Context, _ *mcp.CallToolRequest, in HandleInput) (*mcp.CallToolResult, ExportOutput, error) {
			env, _, err := getHandle(st, in.Handle)
			if err != nil {
				return nil, ExportOutput{}, err
			}
			str, err := blueprint.Encode(env)
			return nil, ExportOutput{BlueprintString: str}, err
		})
}
