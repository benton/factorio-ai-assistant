package blueprint

import (
	"encoding/json"
	"reflect"
	"strings"
)

// jsonFields maps JSON key -> struct field index for t's exported, tagged
// fields. Fields tagged "-" are skipped.
func jsonFields(t reflect.Type) map[string]reflect.StructField {
	out := make(map[string]reflect.StructField, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := f.Name
		if tag, ok := f.Tag.Lookup("json"); ok {
			base := strings.Split(tag, ",")[0]
			if base == "-" {
				continue
			}
			if base != "" {
				name = base
			}
		}
		out[name] = f
	}
	return out
}

// unmarshalWithExtra unmarshals data into the struct pointed to by v and
// returns any JSON keys v does not model, so they can be re-emitted verbatim
// on encode. Known slice fields whose value is the game's `{}` empty-array
// quirk are treated as absent.
func unmarshalWithExtra(data []byte, v any) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	fields := jsonFields(reflect.TypeOf(v).Elem())
	var extra map[string]json.RawMessage
	for k, raw := range m {
		f, known := fields[k]
		if !known {
			if extra == nil {
				extra = map[string]json.RawMessage{}
			}
			extra[k] = raw
			delete(m, k)
			continue
		}
		if f.Type.Kind() == reflect.Slice && strings.TrimSpace(string(raw)) == "{}" {
			delete(m, k)
		}
	}
	filtered, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(filtered, v); err != nil {
		return nil, err
	}
	return extra, nil
}

// marshalWithExtra marshals v and merges extra's keys into the result.
func marshalWithExtra(v any, extra map[string]json.RawMessage) ([]byte, error) {
	base, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(extra) == 0 {
		return base, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	for k, raw := range extra {
		m[k] = raw
	}
	return json.Marshal(m)
}
