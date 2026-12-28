// Package memory is a small file-backed store of notes the bot keeps on
// behalf of players. Memory is per server, not per save.
package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Scope string

const (
	ScopeShared Scope = "shared"
	ScopePlayer Scope = "player"
)

const maxTextChars = 500

var (
	ErrFull     = errors.New("memory is full")
	ErrNotFound = errors.New("note not found")
	ErrInvalid  = errors.New("invalid note")
)

type Note struct {
	ID      string    `json:"id"`
	Scope   Scope     `json:"scope"`
	Player  string    `json:"player,omitempty"`
	Author  string    `json:"author"`
	Text    string    `json:"text"`
	Created time.Time `json:"created"`
}

// Filter selects the player's own notes (Scope player, Player == Filter.Player)
// plus shared notes when IncludeShared is set. Query is a case-insensitive
// substring match on the text.
type Filter struct {
	Player        string
	IncludeShared bool
	Query         string
}

type fileData struct {
	Next  int    `json:"next"`
	Notes []Note `json:"notes"`
}

type Store struct {
	mu   sync.Mutex
	path string
	max  int
	data fileData
	now  func() time.Time
}

// Open loads the store at path. A missing file is an empty store; a corrupt
// file is an error and is left untouched.
func Open(path string, maxNotes int) (*Store, error) {
	s := &Store{path: path, max: maxNotes, now: time.Now}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &s.data); err != nil {
			return nil, fmt.Errorf("memory: corrupt file %s: %w", path, err)
		}
		if err := s.validate(); err != nil {
			return nil, fmt.Errorf("memory: bad data in %s: %w", path, err)
		}
	}
	return s, nil
}

// validate rejects duplicate IDs and unknown scopes, and keeps Next ahead of
// every numeric ID so a hand-edited file cannot cause an ID to be reused.
func (s *Store) validate() error {
	seen := map[string]bool{}
	for _, n := range s.data.Notes {
		if n.Scope != ScopeShared && n.Scope != ScopePlayer {
			return fmt.Errorf("note %q has unknown scope %q", n.ID, n.Scope)
		}
		if seen[n.ID] {
			return fmt.Errorf("duplicate note id %q", n.ID)
		}
		seen[n.ID] = true
		if v, err := strconv.Atoi(strings.TrimPrefix(n.ID, "n")); err == nil && v > s.data.Next {
			s.data.Next = v
		}
	}
	return nil
}

func (s *Store) Add(n Note) (Note, error) {
	n.Text = strings.TrimSpace(n.Text)
	if n.Text == "" || utf8.RuneCountInString(n.Text) > maxTextChars {
		return Note{}, fmt.Errorf("%w: text must be 1-%d characters", ErrInvalid, maxTextChars)
	}
	switch n.Scope {
	case ScopeShared:
		n.Player = ""
	case ScopePlayer:
		if n.Player == "" {
			return Note{}, fmt.Errorf("%w: player note needs a player", ErrInvalid)
		}
	default:
		return Note{}, fmt.Errorf("%w: unknown scope %q", ErrInvalid, n.Scope)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Notes) >= s.max {
		return Note{}, ErrFull
	}
	next := s.data.Next + 1
	n.ID = "n" + strconv.Itoa(next)
	n.Created = s.now().UTC()
	old := s.data
	s.data = fileData{Next: next, Notes: append(append([]Note(nil), old.Notes...), n)}
	if err := s.save(); err != nil {
		s.data = old
		return Note{}, err
	}
	return n, nil
}

func (s *Store) List(f Filter) []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := strings.ToLower(f.Query)
	var out []Note
	for _, n := range s.data.Notes {
		own := n.Scope == ScopePlayer && f.Player != "" && n.Player == f.Player
		shared := n.Scope == ScopeShared && f.IncludeShared
		if !own && !shared {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(n.Text), q) {
			continue
		}
		out = append(out, n)
	}
	// Newest first; equal timestamps keep insertion order.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

func (s *Store) Get(id string) (Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.data.Notes {
		if n.ID == id {
			return n, nil
		}
	}
	return Note{}, ErrNotFound
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, n := range s.data.Notes {
		if n.ID != id {
			continue
		}
		old := s.data
		notes := append(append([]Note(nil), old.Notes[:i]...), old.Notes[i+1:]...)
		s.data = fileData{Next: old.Next, Notes: notes}
		if err := s.save(); err != nil {
			s.data = old
			return err
		}
		return nil
	}
	return ErrNotFound
}

// save writes the data atomically: temp file in the same dir, fsync, rename.
func (s *Store) save() error {
	d := s.data
	if d.Notes == nil {
		d.Notes = []Note{}
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".memory-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	fail := func(err error) error {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := f.Write(b); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
