package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/recess/shared/schemas"
)

// Profile field limits. They match the maxLength values in
// upsert_profile.request.json and the CHECKs in 020_profile_identity, and are
// enforced here too so the rules hold without the schema middleware.
const (
	maxDisplayNameLen = 32
	maxPronounsLen    = 24
	maxBioLen         = 160
)

var (
	titlePattern   = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
	countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

	// The allowed games and banner colours come from the shared schemas so
	// the server, the frontend and the game-server registry test agree.
	gameIDs      = mustLoadEnum("defs/game_id.json")
	bannerColors = mustLoadEnum("defs/banner_color.json")
)

func mustLoadEnum(path string) []string {
	raw, err := schemas.FS.ReadFile(path)
	if err != nil {
		panic(fmt.Sprintf("profile rules: read %s: %v", path, err))
	}
	var doc struct {
		Enum []string `json:"enum"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Enum) == 0 {
		panic(fmt.Sprintf("profile rules: %s has no enum", path))
	}
	return doc.Enum
}

// profileInput is the body of PUT /players/{id}/profile.
type profileInput struct {
	DisplayName  *string `json:"display_name"`
	Pronouns     *string `json:"pronouns"`
	Bio          *string `json:"bio"`
	Country      *string `json:"country"`
	FavoriteGame *string `json:"favorite_game"`
	Title        *string `json:"title"`
	BannerColor  *string `json:"banner_color"`
}

// normalize trims every field and turns empty ones into nil, so a free-text
// field can be cleared with an empty string as well as by leaving it out
// (the schema rejects "" for the enum and title fields).
func (in *profileInput) normalize() {
	for _, f := range []**string{&in.DisplayName, &in.Pronouns, &in.Bio, &in.Country, &in.FavoriteGame, &in.Title, &in.BannerColor} {
		if *f == nil {
			continue
		}
		v := strings.TrimSpace(**f)
		if v == "" {
			*f = nil
			continue
		}
		*f = &v
	}
}

var errInvalidProfile = errors.New("invalid profile")

// validate returns an error naming the first bad field. Messages never echo
// the submitted value.
func (in profileInput) validate() error {
	if err := checkText("display_name", in.DisplayName, maxDisplayNameLen, false); err != nil {
		return err
	}
	if err := checkText("pronouns", in.Pronouns, maxPronounsLen, false); err != nil {
		return err
	}
	if err := checkText("bio", in.Bio, maxBioLen, true); err != nil {
		return err
	}
	if in.Country != nil && !countryPattern.MatchString(*in.Country) {
		return fmt.Errorf("%w: country must be an ISO 3166-1 alpha-2 code", errInvalidProfile)
	}
	if in.FavoriteGame != nil && !slices.Contains(gameIDs, *in.FavoriteGame) {
		return fmt.Errorf("%w: unknown favorite_game", errInvalidProfile)
	}
	if in.Title != nil && !titlePattern.MatchString(*in.Title) {
		return fmt.Errorf("%w: invalid title", errInvalidProfile)
	}
	if in.BannerColor != nil && !slices.Contains(bannerColors, *in.BannerColor) {
		return fmt.Errorf("%w: unknown banner_color", errInvalidProfile)
	}
	return nil
}

// Format characters (Cf) that text needs: the joiners that build emoji
// sequences (person at a laptop, the rainbow flag) and shape Persian and
// Indic words, and the tag characters of subdivision flags (England is
// U+1F3F4, the tags for "gbeng", then U+E007F).
const (
	zeroWidthNonJoiner = '\u200C'
	zeroWidthJoiner    = '\u200D'
	blackFlag          = '\U0001F3F4'
	tagFirst           = '\U000E0020'
	tagLast            = '\U000E007E'
	cancelTag          = '\U000E007F'
)

// checkText enforces a rune limit and rejects control characters (Cc) and
// format characters (Cf: bidi overrides and isolates, zero-width spaces) that
// would let a name hide or reverse text. Only the joiners and the tags of a
// flag sequence are allowed: tags are invisible, so they count only in a run
// that starts right after a black flag and ends with the cancel tag. The bio
// may contain line breaks; single-line fields may not.
func checkText(field string, v *string, maxLen int, multiline bool) error {
	if v == nil {
		return nil
	}
	if utf8.RuneCountInString(*v) > maxLen {
		return fmt.Errorf("%w: %s exceeds %d characters", errInvalidProfile, field, maxLen)
	}
	bad := fmt.Errorf("%w: %s contains control characters", errInvalidProfile, field)
	var prev rune
	for _, r := range *v {
		if isTag(prev) && !isTag(r) && r != cancelTag {
			return bad // a tag run that never closes
		}
		ok := true
		switch {
		case r == '\n' && multiline:
		case r == zeroWidthNonJoiner, r == zeroWidthJoiner:
		case isTag(r):
			ok = prev == blackFlag || isTag(prev)
		case r == cancelTag:
			ok = isTag(prev)
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			ok = false
		}
		if !ok {
			return bad
		}
		prev = r
	}
	if isTag(prev) {
		return bad
	}
	return nil
}

func isTag(r rune) bool { return r >= tagFirst && r <= tagLast }
