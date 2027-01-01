package api

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	sharedmw "github.com/recess/shared/middleware"
)

const (
	personAtLaptop = "\U0001F469\u200D\U0001F4BB dev"                                         // woman, ZWJ, laptop
	rainbowFlag    = "\U0001F3F3\uFE0F\u200D\U0001F308"                                       // white flag, VS16, ZWJ, rainbow
	englandFlag    = "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F" // black flag, tags "gbeng", cancel
	persianZWNJ    = "\u0645\u06CC\u200C\u062E\u0648\u0627\u0647\u0645"                       // mi-khaham, ZWNJ after the prefix
)

// Emoji sequences and scripts that need the joiners pass in every text field.
func TestCheckText_AcceptsJoinersAndTagFlags(t *testing.T) {
	for name, v := range map[string]string{
		"zwj sequence":      personAtLaptop,
		"rainbow flag":      rainbowFlag,
		"england flag":      englandFlag,
		"zwnj persian word": persianZWNJ,
		"two tag flags":     englandFlag + " " + englandFlag,
		"flag then text":    englandFlag + "fan",
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkText("bio", &v, maxBioLen, true); err != nil {
				t.Errorf("checkText(%q) = %v, want nil", v, err)
			}
		})
	}
}

// Control, bidi and zero-width characters stay refused, and tags only count
// inside a closed flag sequence.
func TestCheckText_RefusesHiddenCharacters(t *testing.T) {
	for name, v := range map[string]string{
		"bell":                    "a\u0007b",
		"lre":                     "a\u202Ab",
		"rlo":                     "a\u202Eb",
		"lri":                     "a\u2066b",
		"pdi":                     "a\u2069b",
		"lrm":                     "a\u200Eb",
		"rlm":                     "a\u200Fb",
		"zero width space":        "a\u200Bb",
		"word joiner":             "a\u2060b",
		"byte order mark":         "a\uFEFFb",
		"tag without flag":        "a\U000E0041b",
		"tags after other char":   "x\U000E0067\U000E0062\U000E007F",
		"unclosed tags at end":    "\U0001F3F4\U000E0067\U000E0062",
		"unclosed tags then text": "\U0001F3F4\U000E0067abc",
		"cancel without tags":     "\U0001F3F4\U000E007F",
		"lone cancel":             "a\U000E007F",
	} {
		t.Run(name, func(t *testing.T) {
			err := checkText("bio", &v, maxBioLen, true)
			if !errors.Is(err, errInvalidProfile) {
				t.Errorf("checkText(%q) = %v, want errInvalidProfile", v, err)
			}
		})
	}
}

// The same inputs pass the full PUT, through the schema middleware too.
func TestUpsertProfile_AcceptsEmojiSequences(t *testing.T) {
	playerID := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/profile", playerID)
	for layer, router := range map[string]http.Handler{"handler": newTestRouter(newMockStore()), "schema": newSchemaRouter(t, newMockStore())} {
		rec := putJSONAs(t, router, path, playerID, sharedmw.RolePlayer, map[string]any{
			"display_name": personAtLaptop,
			"pronouns":     rainbowFlag,
			"bio":          englandFlag + " " + persianZWNJ,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d: %s", layer, rec.Code, rec.Body.String())
		}
	}
}
