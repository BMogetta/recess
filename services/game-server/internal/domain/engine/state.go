package engine

import (
	"encoding/json"
	"unicode/utf8"
)

// DeepCopyData returns a deep copy of data so the caller can mutate the
// result without affecting the original. Plugins call this at the entry of
// ApplyMove to keep the reducer pure: same state + same move must produce
// the same new state without touching the caller's map. The bot clones every
// search state with it too, thousands of times per move.
//
// The copy is exactly what a JSON round-trip would return (the shape the
// runtime reloads from Postgres): numbers become float64, slices []any and
// maps map[string]any. It is built by hand for the value types game states
// use; any other value goes through encoding/json on its own, so the result
// never differs from the round-trip it replaces for JSON-safe Data (valid
// UTF-8 keys, finite numbers). Values JSON cannot encode, which the Data
// contract rules out, are kept as is: NaN and infinities are copied, and an
// unencodable composite value is returned uncopied.
func DeepCopyData(data map[string]any) map[string]any {
	if data == nil {
		return nil
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		out[jsonString(k)] = copyJSONValue(v)
	}
	return out
}

// copyJSONValue returns v as json.Unmarshal would decode json.Marshal(v)
// into an any.
func copyJSONValue(v any) any {
	// Strings, bools and float64s are immutable, so the original interface
	// value is returned as is: re-boxing it would only cost an allocation.
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if utf8.ValidString(x) {
			return v
		}
		return jsonString(x)
	case bool, float64:
		return v
	case int:
		return float64(x)
	case int8:
		return float64(x)
	case int16:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case map[string]any:
		if x == nil {
			return nil
		}
		return DeepCopyData(x)
	case []any:
		if x == nil {
			return nil
		}
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = copyJSONValue(e)
		}
		return out
	case []string:
		if x == nil {
			return nil
		}
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jsonString(e)
		}
		return out
	case []int:
		if x == nil {
			return nil
		}
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = float64(e)
		}
		return out
	case [9]string:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jsonString(e)
		}
		return out
	case map[string]string:
		if x == nil {
			return nil
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[jsonString(k)] = jsonString(e)
		}
		return out
	case map[string]int:
		if x == nil {
			return nil
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[jsonString(k)] = float64(e)
		}
		return out
	case map[string][]string:
		if x == nil {
			return nil
		}
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[jsonString(k)] = copyJSONValue(e)
		}
		return out
	}
	return copyViaJSON(v)
}

// jsonString returns s as it survives a JSON round-trip: unchanged when it
// is valid UTF-8, which game strings always are.
func jsonString(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return copyViaJSON(s).(string)
}

func copyViaJSON(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return v
	}
	return out
}
