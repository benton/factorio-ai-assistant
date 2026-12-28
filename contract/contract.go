// Package contract loads the golden RCON fixtures shared by the Lua and Go test
// suites and compares decoded JSON the way both suites must.
package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Fixture is one request/response pair from fixtures/<function>/<case>.json.
type Fixture struct {
	Function string
	Case     string
	GoOnly   bool            `json:"go_only"`
	Request  json.RawMessage `json:"request"`
	Response json.RawMessage `json:"response"`
}

// Dir is the absolute path of this package's directory.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

// Load returns every fixture, sorted by function then case.
func Load() ([]Fixture, error) {
	paths, err := filepath.Glob(filepath.Join(Dir(), "fixtures", "*", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	out := make([]Fixture, 0, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var f Fixture
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, &os.PathError{Op: "decode", Path: p, Err: err}
		}
		f.Function = filepath.Base(filepath.Dir(p))
		f.Case = strings.TrimSuffix(filepath.Base(p), ".json")
		out = append(out, f)
	}
	return out, nil
}

// Wildcard in an expected value matches any actual value.
const Wildcard = "<any>"

// Equal compares decoded JSON values. An empty object equals an empty array,
// since Factorio's table_to_json cannot tell them apart.
func Equal(want, got any) bool {
	if s, ok := want.(string); ok && s == Wildcard {
		return true
	}
	if isEmpty(want) && isEmpty(got) {
		return true
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for k, wv := range w {
			gv, ok := g[k]
			if !ok || !Equal(wv, gv) {
				return false
			}
		}
		return true
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !Equal(w[i], g[i]) {
				return false
			}
		}
		return true
	default:
		return want == got
	}
}

// EqualJSON decodes both documents and compares them with Equal.
func EqualJSON(want, got []byte) (bool, error) {
	var w, g any
	if err := json.Unmarshal(want, &w); err != nil {
		return false, err
	}
	if err := json.Unmarshal(got, &g); err != nil {
		return false, err
	}
	return Equal(w, g), nil
}

func isEmpty(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		return len(x) == 0
	case []any:
		return len(x) == 0
	}
	return false
}
