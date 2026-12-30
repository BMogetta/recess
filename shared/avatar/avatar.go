// Package avatar validates player avatar specs and generates the default one.
//
// An avatar is never stored as an image: clients render it as SVG from a
// small versioned spec (defs/avatar_spec.json). Every option is an enum read
// from that schema, so the schema stays the single source of truth for which
// parts and colours exist, and no free-form string can reach the renderer.
//
// Default derives a spec from the player id. The frontend implements the
// same algorithm (src/ui/avatar/avatarSpec.ts) so an account without a
// stored spec looks the same before and after its profile is loaded; both
// test suites check testdata/defaults.json to keep them in step.
package avatar

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"sort"

	"github.com/recess/shared/schemas"
)

const (
	// Version is the only spec version the server accepts and generates.
	Version = 1
	// Style is the only DiceBear style in use.
	Style = "lorelei"
	// None marks an optional part (beard, glasses, ...) as absent. It is
	// always the first value of an optional part's enum.
	None = "none"
)

// Spec is the stored avatar. Options maps a Lorelei option key to one of
// the values its enum allows.
type Spec struct {
	Version int               `json:"version"`
	Style   string            `json:"style"`
	Options map[string]string `json:"options"`
}

// defaultProbability is the chance, in percent, that a default avatar shows
// an optional part. The values follow Lorelei's own defaults so generated
// faces look like DiceBear's. Keep in step with DEFAULT_PROBABILITY in the
// frontend.
var defaultProbability = map[string]uint32{
	"beard":           5,
	"earrings":        10,
	"freckles":        5,
	"glasses":         10,
	"hairAccessories": 5,
}

// options holds each option key with its allowed values, in schema order.
var options = mustLoadOptions()

func mustLoadOptions() map[string][]string {
	raw, err := schemas.FS.ReadFile("defs/avatar_spec.json")
	if err != nil {
		panic(fmt.Sprintf("avatar: read schema: %v", err))
	}
	var doc struct {
		Properties struct {
			Options struct {
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"options"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(fmt.Sprintf("avatar: parse schema: %v", err))
	}
	out := make(map[string][]string, len(doc.Properties.Options.Properties))
	for key, prop := range doc.Properties.Options.Properties {
		if len(prop.Enum) == 0 {
			panic(fmt.Sprintf("avatar: option %q has no enum", key))
		}
		out[key] = prop.Enum
	}
	return out
}

// OptionKeys returns every option key, sorted.
func OptionKeys() []string {
	keys := make([]string, 0, len(options))
	for k := range options {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Values returns the allowed values of an option in schema order, or nil
// for an unknown key.
func Values(key string) []string {
	return append([]string(nil), options[key]...)
}

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid avatar spec")

// Validate checks that s names the current version and style and sets every
// option to an allowed value, with no unknown option. It mirrors the JSON
// Schema so the rule holds even where the schema middleware does not run.
func Validate(s Spec) error {
	if s.Version != Version {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalid, s.Version)
	}
	if s.Style != Style {
		return fmt.Errorf("%w: unsupported style", ErrInvalid)
	}
	if len(s.Options) != len(options) {
		return fmt.Errorf("%w: expected %d options, got %d", ErrInvalid, len(options), len(s.Options))
	}
	for key, value := range s.Options {
		allowed, ok := options[key]
		if !ok {
			return fmt.Errorf("%w: unknown option", ErrInvalid)
		}
		if !contains(allowed, value) {
			return fmt.Errorf("%w: option %s has a value outside its enum", ErrInvalid, key)
		}
	}
	return nil
}

// Default returns the deterministic avatar of a player without a stored
// spec. Each option is picked independently from an FNV-1a hash of
// "<playerID>:<optionKey>" over its values sorted bytewise (without "none"):
// a required part takes sorted[hash % n]; an optional part is present when
// hash % 100 is below its probability, and then takes
// sorted[(hash / 100) % n].
//
// Sorting makes the pick independent of enum order. The frontend cannot
// rely on that order: zod keeps enum values as object keys, and JavaScript
// moves integer-like keys (a colour such as "724133") to the front.
func Default(playerID string) Spec {
	opts := make(map[string]string, len(options))
	for key, values := range options {
		h := hash(playerID + ":" + key)
		optional := values[0] == None
		choices := make([]string, 0, len(values))
		for _, v := range values {
			if v != None {
				choices = append(choices, v)
			}
		}
		sort.Strings(choices)
		n := uint32(len(choices))
		switch {
		case !optional:
			opts[key] = choices[h%n]
		case h%100 < defaultProbability[key]:
			opts[key] = choices[(h/100)%n]
		default:
			opts[key] = None
		}
	}
	return Spec{Version: Version, Style: Style, Options: opts}
}

func hash(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

func contains(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}
