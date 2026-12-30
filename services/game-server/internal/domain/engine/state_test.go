package engine

import (
	"encoding/json"
	"math"
	"math/rand"
	"reflect"
	"testing"
)

type namedCard string

type wireLike struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func jsonCopy(t *testing.T, data map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestDeepCopyData_MatchesJSONRoundTrip covers every shape the hand-written
// copy handles, plus types it hands to encoding/json, against the JSON
// round-trip it replaced.
func TestDeepCopyData_MatchesJSONRoundTrip(t *testing.T) {
	data := map[string]any{
		"nil":          nil,
		"string":       "alice",
		"bad_utf8":     "a\xffb",
		"bool":         true,
		"float":        1.5,
		"int":          7,
		"big_int":      int64(1) << 60,
		"int8":         int8(-3),
		"int16":        int16(300),
		"int32":        int32(-70000),
		"float32":      float32(0.1),
		"uint8":        uint8(200),
		"strings":      []string{"a", "b"},
		"nil_strings":  []string(nil),
		"empty_slice":  []string{},
		"ints":         []int{1, 2, 3},
		"board":        [9]string{"X", "", "O"},
		"anys":         []any{"x", 2, []string{"y"}, map[string]any{"z": 1}, nil},
		"nil_anys":     []any(nil),
		"map":          map[string]any{"k": []int{4}, "m": map[string]int{"a": 1}},
		"nil_map":      map[string]any(nil),
		"str_map":      map[string]string{"p1": "X"},
		"int_map":      map[string]int{"p1": 2},
		"hands":        map[string][]string{"p1": {"guard"}, "p2": {}, "p3": nil},
		"named":        namedCard("guard"),
		"named_slice":  []namedCard{"guard", "spy"},
		"struct":       wireLike{Name: "n", Count: 3},
		"struct_ptr":   &wireLike{Name: "p", Count: 4},
		"structs":      []wireLike{{Name: "a"}},
		"bad\xffkey":   1,
		"nested_typed": map[string]any{"deep": []any{map[string]string{"a": "b"}}},
	}
	got := DeepCopyData(data)
	if want := jsonCopy(t, data); !reflect.DeepEqual(got, want) {
		t.Fatalf("copy differs from the JSON round-trip:\ngot:  %#v\nwant: %#v", got, want)
	}
	if DeepCopyData(nil) != nil {
		t.Error("nil data must copy to nil, as JSON null does")
	}
}

// randomValue builds a random JSON-ish value out of the shapes game states
// hold, nested up to depth.
func randomValue(rng *rand.Rand, depth int) any {
	n := rng.Intn(4)
	switch k := rng.Intn(12); {
	case k == 0:
		return nil
	case k == 1:
		return rng.Intn(2) == 0
	case k == 2:
		return rng.Intn(1000) - 500
	case k == 3:
		return rng.NormFloat64()
	case k == 4:
		s := make([]string, n)
		for i := range s {
			s[i] = string(rune('a' + rng.Intn(26)))
		}
		return s
	case k == 5:
		m := map[string]int{}
		for i := 0; i < n; i++ {
			m[string(rune('a'+i))] = rng.Intn(9)
		}
		return m
	case k == 6:
		m := map[string][]string{}
		for i := 0; i < n; i++ {
			m[string(rune('a'+i))] = []string{"x"}
		}
		return m
	case depth > 0 && k < 9:
		s := make([]any, n)
		for i := range s {
			s[i] = randomValue(rng, depth-1)
		}
		return s
	case depth > 0:
		m := map[string]any{}
		for i := 0; i < n; i++ {
			m[string(rune('a'+i))] = randomValue(rng, depth-1)
		}
		return m
	}
	return "leaf"
}

func TestDeepCopyData_RandomValuesMatchJSONAndShareNothing(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 500; i++ {
		data := map[string]any{}
		for k := 0; k < 6; k++ {
			data[string(rune('a'+k))] = randomValue(rng, 4)
		}
		before := jsonCopy(t, data)
		got := DeepCopyData(data)
		if !reflect.DeepEqual(got, before) {
			t.Fatalf("case %d: copy differs from the JSON round-trip:\ngot:  %#v\nwant: %#v", i, got, before)
		}
		scribble(got)
		if after := jsonCopy(t, data); !reflect.DeepEqual(after, before) {
			t.Fatalf("case %d: mutating the copy changed the original", i)
		}
	}
}

// scribble overwrites every element of every map and slice in v.
func scribble(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			scribble(e)
			if _, nested := e.(map[string]any); !nested {
				if _, nested := e.([]any); !nested {
					x[k] = "scribbled"
				}
			}
		}
		x["added"] = true
	case []any:
		for i, e := range x {
			scribble(e)
			if _, nested := e.(map[string]any); !nested {
				if _, nested := e.([]any); !nested {
					x[i] = math.Pi
				}
			}
		}
	}
}

func BenchmarkDeepCopyData(b *testing.B) {
	data := map[string]any{
		"players": []string{"p1", "p2", "p3"},
		"hands":   map[string]any{"p1": []any{"guard"}, "p2": []any{"spy"}, "p3": []any{}},
		"deck":    []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"},
		"tokens":  map[string]any{"p1": 1.0, "p2": 0.0, "p3": 2.0},
		"round":   3.0,
		"phase":   "playing",
	}
	b.Run("hand-written", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = DeepCopyData(data)
		}
	})
	b.Run("json", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			raw, _ := json.Marshal(data)
			var out map[string]any
			_ = json.Unmarshal(raw, &out)
		}
	})
}
