package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bentonroberts.com/factorio/mcp/internal/chat"
	"bentonroberts.com/factorio/mcp/internal/domain"
	"bentonroberts.com/factorio/mcp/internal/memory"
)

var people = map[domain.PlayerIndex]chat.Requester{
	1: {Index: 1, Name: "alice", Admin: true, CanBuild: true},
	2: {Index: 2, Name: "bob", CanBuild: true},
	3: {Index: 3, Name: "carol"},
}

func memSession(t *testing.T, max int, w, sw WritePolicy) (*mcp.ClientSession, *memory.Store, *domain.PlayerIndex) {
	t.Helper()
	st, err := memory.Open(filepath.Join(t.TempDir(), "m.json"), max)
	if err != nil {
		t.Fatal(err)
	}
	cur := new(domain.PlayerIndex)
	*cur = 1
	cs := connectOpts(t, &fakeGame{}, Options{Memory: st, MemoryWriters: w, MemorySharedWriters: sw,
		Requester: func(p domain.PlayerIndex) (chat.Requester, bool) {
			r, ok := people[p]
			return r, ok && p == *cur
		}})
	return cs, st, cur
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.Content)
	return string(b), res.IsError
}

func TestMemoryToolsAbsentWithoutStore(t *testing.T) {
	res, err := connect(t, &fakeGame{}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := toolNames(res); strings.Contains(n, "remember") || strings.Contains(n, "recall") || strings.Contains(n, "forget") {
		t.Fatal(n)
	}
}

func TestMemoryRequesterMismatch(t *testing.T) {
	cs, _, cur := memSession(t, 10, WriteTalkers, WriteTalkers)
	*cur = 2
	for name, args := range map[string]map[string]any{
		"remember": {"player_index": 1, "text": "x"},
		"recall":   {"player_index": 1},
		"forget":   {"player_index": 1, "id": "n1"},
	} {
		out, isErr := call(t, cs, name, args)
		if !isErr || !strings.Contains(out, "only for the player who just asked") {
			t.Fatalf("%s: %v %s", name, isErr, out)
		}
	}
}

func TestMemoryWritePolicies(t *testing.T) {
	cases := []struct {
		pol     WritePolicy
		allowed map[domain.PlayerIndex]bool
	}{
		{WriteAdmins, map[domain.PlayerIndex]bool{1: true, 2: false, 3: false}},
		{WriteBuilders, map[domain.PlayerIndex]bool{1: true, 2: true, 3: false}},
		{WriteTalkers, map[domain.PlayerIndex]bool{1: true, 2: true, 3: true}},
	}
	for _, c := range cases {
		for _, scope := range []string{"player", "shared"} {
			for p, want := range c.allowed {
				cs, st, cur := memSession(t, 10, c.pol, c.pol)
				*cur = p
				out, isErr := call(t, cs, "remember", map[string]any{"player_index": int(p), "text": "hi", "scope": scope})
				if isErr == want {
					t.Fatalf("%s/%s/p%d: isErr=%v %s", c.pol, scope, p, isErr, out)
				}
				if got := len(st.List(memory.Filter{Player: people[p].Name, IncludeShared: true})); (got == 1) != want {
					t.Fatalf("%s/%s/p%d: stored %d", c.pol, scope, p, got)
				}
			}
		}
	}
}

func TestMemoryDefaultScopeAndAuthor(t *testing.T) {
	cs, st, _ := memSession(t, 10, WriteBuilders, WriteAdmins)
	if out, isErr := call(t, cs, "remember", map[string]any{"player_index": 1, "text": "base at 0,0"}); isErr {
		t.Fatal(out)
	}
	n, _ := st.Get("n1")
	if n.Scope != memory.ScopePlayer || n.Player != "alice" || n.Author != "alice" {
		t.Fatalf("%+v", n)
	}
	if out, isErr := call(t, cs, "remember", map[string]any{"player_index": 1, "text": "x", "scope": "bogus"}); !isErr {
		t.Fatal(out)
	}
}

func TestMemoryPrivacyAndQuery(t *testing.T) {
	cs, st, cur := memSession(t, 10, WriteTalkers, WriteTalkers)
	st.Add(memory.Note{Scope: memory.ScopePlayer, Player: "alice", Author: "alice", Text: "alice secret"})
	st.Add(memory.Note{Scope: memory.ScopeShared, Author: "alice", Text: "shared Iron base"})
	st.Add(memory.Note{Scope: memory.ScopePlayer, Player: "bob", Author: "bob", Text: "bob iron"})
	*cur = 2
	out, isErr := call(t, cs, "recall", map[string]any{"player_index": 2})
	if isErr || strings.Contains(out, "alice secret") || !strings.Contains(out, "shared Iron base") || !strings.Contains(out, "bob iron") {
		t.Fatalf("%v %s", isErr, out)
	}
	out, _ = call(t, cs, "recall", map[string]any{"player_index": 2, "query": "SHARED"})
	if !strings.Contains(out, "shared Iron base") || strings.Contains(out, "bob iron") {
		t.Fatal(out)
	}
	out, isErr = call(t, cs, "recall", map[string]any{"player_index": 2, "query": "zzz"})
	if isErr || !strings.Contains(out, `\"notes\":[]`) {
		t.Fatal(out)
	}
}

func TestMemoryForgetRules(t *testing.T) {
	cs, st, cur := memSession(t, 10, WriteTalkers, WriteTalkers)
	st.Add(memory.Note{Scope: memory.ScopePlayer, Player: "alice", Author: "alice", Text: "a"}) // n1
	st.Add(memory.Note{Scope: memory.ScopeShared, Author: "bob", Text: "s"})                    // n2
	st.Add(memory.Note{Scope: memory.ScopeShared, Author: "bob", Text: "s2"})                   // n3
	st.Add(memory.Note{Scope: memory.ScopePlayer, Player: "bob", Author: "bob", Text: "b"})     // n4
	try := func(p domain.PlayerIndex, id string, wantOK bool) {
		t.Helper()
		*cur = p
		out, isErr := call(t, cs, "forget", map[string]any{"player_index": int(p), "id": id})
		if isErr == wantOK {
			t.Fatalf("p%d %s: %v %s", p, id, isErr, out)
		}
	}
	try(2, "n1", false) // bob vs alice's player note
	try(1, "n4", false) // even an admin cannot delete others' player notes
	try(3, "n2", false) // other non-admin vs shared
	try(2, "n2", true)  // author
	try(1, "n3", true)  // admin
	try(1, "n1", true)  // own
	try(2, "n9", false) // missing
	if out, _ := call(t, cs, "forget", map[string]any{"player_index": 2, "id": "n9"}); !strings.Contains(out, "not found") {
		t.Fatal(out)
	}
}

func TestMemoryFull(t *testing.T) {
	cs, _, _ := memSession(t, 1, WriteTalkers, WriteTalkers)
	call(t, cs, "remember", map[string]any{"player_index": 1, "text": "one"})
	out, isErr := call(t, cs, "remember", map[string]any{"player_index": 1, "text": "two"})
	if !isErr || !strings.Contains(out, "full") {
		t.Fatal(out)
	}
}

func TestParseWritePolicy(t *testing.T) {
	for _, s := range []string{"admins", "builders", "talkers"} {
		if p, err := ParseWritePolicy(s); err != nil || string(p) != s {
			t.Fatal(s, err)
		}
	}
	if _, err := ParseWritePolicy("everyone"); err == nil {
		t.Fatal("want error")
	}
}

func TestRecallLimit(t *testing.T) {
	cs, st, _ := memSession(t, 100, WriteTalkers, WriteTalkers)
	for i := 0; i < 51; i++ {
		st.Add(memory.Note{Scope: memory.ScopeShared, Author: "alice", Text: "note"})
	}
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "recall", Arguments: map[string]any{"player_index": 1}})
	if err != nil || res.IsError {
		t.Fatal(err, res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out struct {
		Notes []memory.Note `json:"notes"`
		More  bool          `json:"more"`
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Notes) != 50 || !out.More {
		t.Fatalf("%v notes=%d more=%v", err, len(out.Notes), out.More)
	}
	st.Delete("n1")
	res, _ = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "recall", Arguments: map[string]any{"player_index": 1}})
	b, _ = json.Marshal(res.StructuredContent)
	out.Notes, out.More = nil, false
	json.Unmarshal(b, &out)
	if len(out.Notes) != 50 || out.More {
		t.Fatalf("notes=%d more=%v", len(out.Notes), out.More)
	}
}
