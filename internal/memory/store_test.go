package memory

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T, max int) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "memory.json")
	s, err := Open(p, max)
	if err != nil {
		t.Fatal(err)
	}
	return s, p
}

func TestRoundTripAcrossReopen(t *testing.T) {
	s, p := open(t, 10)
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s.now = func() time.Time { return fixed }
	n, err := s.Add(Note{Scope: ScopeShared, Author: "bob", Text: "  hello  "})
	if err != nil {
		t.Fatal(err)
	}
	if n.ID != "n1" || n.Text != "hello" || !n.Created.Equal(fixed) {
		t.Fatalf("bad note %+v", n)
	}
	s2, err := Open(p, 10)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s2.Get("n1")
	if err != nil || got.Text != "hello" || got.Author != "bob" {
		t.Fatalf("got %+v %v", got, err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
}

func TestMissingFileIsEmpty(t *testing.T) {
	s, p := open(t, 3)
	if len(s.List(Filter{IncludeShared: true})) != 0 {
		t.Fatal("expected empty")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("file should not exist yet")
	}
}

func TestCap(t *testing.T) {
	s, _ := open(t, 2)
	for i := 0; i < 2; i++ {
		if _, err := s.Add(Note{Scope: ScopeShared, Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Add(Note{Scope: ScopeShared, Text: "x"}); !errors.Is(err, ErrFull) {
		t.Fatalf("want ErrFull, got %v", err)
	}
}

func TestInvalidText(t *testing.T) {
	s, _ := open(t, 5)
	for _, txt := range []string{"", "   \n", strings.Repeat("a", 501)} {
		if _, err := s.Add(Note{Scope: ScopeShared, Text: txt}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: want ErrInvalid, got %v", txt, err)
		}
	}
	if _, err := s.Add(Note{Scope: ScopeShared, Text: strings.Repeat("é", 500)}); err != nil {
		t.Fatalf("500 chars should pass: %v", err)
	}
	if _, err := s.Add(Note{Scope: "bogus", Text: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad scope: %v", err)
	}
	if _, err := s.Add(Note{Scope: ScopePlayer, Text: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("player note without player: %v", err)
	}
}

func TestAtomicWriteFailureKeepsOriginal(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores dir perms")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "memory.json")
	s, _ := Open(p, 5)
	if _, err := s.Add(Note{Scope: ScopeShared, Text: "keep"}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if _, err := s.Add(Note{Scope: ScopeShared, Text: "lost"}); err == nil {
		t.Fatal("expected write error")
	}
	os.Chmod(dir, 0o700)
	after, _ := os.ReadFile(p)
	if string(before) != string(after) {
		t.Fatal("file changed")
	}
	if len(s.List(Filter{IncludeShared: true})) != 1 {
		t.Fatal("memory state should roll back")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Fatalf("stray files: %v", ents)
	}
}

func TestCorruptFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "memory.json")
	os.WriteFile(p, []byte("{not json"), 0o600)
	if _, err := Open(p, 5); err == nil {
		t.Fatal("expected error")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "{not json" {
		t.Fatal("corrupt file overwritten")
	}
}

func TestConcurrentAdds(t *testing.T) {
	s, p := open(t, 1000)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := s.Add(Note{Scope: ScopeShared, Text: fmt.Sprint(i)}); err != nil {
				t.Error(err)
			}
			s.List(Filter{IncludeShared: true})
		}(i)
	}
	wg.Wait()
	s2, err := Open(p, 1000)
	if err != nil {
		t.Fatal(err)
	}
	l := s2.List(Filter{IncludeShared: true})
	ids := map[string]bool{}
	for _, n := range l {
		ids[n.ID] = true
	}
	if len(l) != 50 || len(ids) != 50 {
		t.Fatalf("got %d notes, %d ids", len(l), len(ids))
	}
}

func TestIDNeverReused(t *testing.T) {
	s, p := open(t, 5)
	s.Add(Note{Scope: ScopeShared, Text: "a"})
	s.Add(Note{Scope: ScopeShared, Text: "b"})
	if err := s.Delete("n2"); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(p, 5)
	n, _ := s2.Add(Note{Scope: ScopeShared, Text: "c"})
	if n.ID != "n3" {
		t.Fatalf("id %s", n.ID)
	}
	if err := s2.Delete("n99"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s2.Get("n99"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestListFilter(t *testing.T) {
	s, _ := open(t, 20)
	tick := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { tick = tick.Add(time.Minute); return tick }
	s.Add(Note{Scope: ScopeShared, Text: "Shared Base at X"})
	s.Add(Note{Scope: ScopePlayer, Player: "alice", Text: "alice secret"})
	s.Add(Note{Scope: ScopePlayer, Player: "bob", Text: "bob secret"})
	s.Add(Note{Scope: ScopeShared, Text: "other"})

	ids := func(l []Note) string {
		var o []string
		for _, n := range l {
			o = append(o, n.ID)
		}
		return strings.Join(o, ",")
	}
	if g := ids(s.List(Filter{Player: "alice", IncludeShared: true})); g != "n4,n2,n1" {
		t.Fatalf("alice+shared: %s", g)
	}
	if g := ids(s.List(Filter{Player: "bob"})); g != "n3" {
		t.Fatalf("bob only: %s", g)
	}
	if g := ids(s.List(Filter{IncludeShared: true})); g != "n4,n1" {
		t.Fatalf("shared only: %s", g)
	}
	if g := ids(s.List(Filter{Player: "bob", IncludeShared: true, Query: "SHARED base"})); g != "n1" {
		t.Fatalf("query: %s", g)
	}
	if g := ids(s.List(Filter{})); g != "" {
		t.Fatalf("empty filter: %s", g)
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "memory.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenRaisesNextToHighestID(t *testing.T) {
	p := writeFile(t, `{"next":1,"notes":[{"id":"n7","scope":"shared","author":"a","text":"x"}]}`)
	s, err := Open(p, 10)
	if err != nil {
		t.Fatal(err)
	}
	n, err := s.Add(Note{Scope: ScopeShared, Author: "a", Text: "y"})
	if err != nil || n.ID != "n8" {
		t.Fatalf("%v %v", n.ID, err)
	}
}

func TestOpenRejectsBadData(t *testing.T) {
	for name, c := range map[string]string{
		"duplicate id":  `{"next":2,"notes":[{"id":"n1","scope":"shared","text":"a"},{"id":"n1","scope":"shared","text":"b"}]}`,
		"unknown scope": `{"next":1,"notes":[{"id":"n1","scope":"galaxy","text":"a"}]}`,
	} {
		p := writeFile(t, c)
		if _, err := Open(p, 10); err == nil {
			t.Fatalf("%s: expected error", name)
		}
		if b, _ := os.ReadFile(p); string(b) != c {
			t.Fatalf("%s: file changed", name)
		}
	}
}
