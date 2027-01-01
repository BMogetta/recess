package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/recess/services/chat-service/internal/gif"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/featureflags"
)

// FlagChatGifsEnabled is the Unleash flag that turns GIF search and GIF
// sends off. Unknown (cold start, Unleash unreachable) counts as ON; the
// feature still needs GIPHY_API_KEY.
const FlagChatGifsEnabled = "chat-gifs-enabled"

// GifSource searches GIPHY and resolves GIFs it served (gif.Service). Nil
// turns the feature off.
type GifSource interface {
	Enabled() bool
	Search(ctx context.Context, q, lang string, offset int) (gif.Page, error)
	Lookup(ctx context.Context, id string) (gif.Gif, error)
}

// gifsOn reports whether GIF search and sends are available: a key is
// configured and the flag is not off.
func gifsOn(gifs GifSource, flags featureflags.Checker) bool {
	if gifs == nil || !gifs.Enabled() {
		return false
	}
	return flags == nil || flags.IsEnabled(FlagChatGifsEnabled, true)
}

// GET /api/v1/dm/gifs/config
// Tells the client whether to show the GIF button. Public to any signed-in
// player: it reveals only whether the feature is on.
func handleGifConfig(gifs GifSource, flags featureflags.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": gifsOn(gifs, flags)})
	}
}

// GET /api/v1/dm/gifs?q=&offset=&lang=
// Searches GIPHY (trending when q is empty), rated PG at most. The route
// sits under /api/v1/dm because both ingresses (compose and k8s) already
// send that prefix to chat-service; it serves room chat too.
func handleSearchGifs(gifs GifSource, flags featureflags.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !gifsOn(gifs, flags) {
			writeError(w, http.StatusServiceUnavailable, "gif_search_disabled")
			return
		}
		offset := 0
		if v := r.URL.Query().Get("offset"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid offset")
				return
			}
			offset = n
		}
		page, err := gifs.Search(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("lang"), offset)
		if err != nil {
			writeGifError(w, r, err)
			return
		}
		// GIPHY's terms ask clients not to cache API responses.
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, page)
	}
}

// writeGifError maps a gif.Service error to a response. The upstream error
// is logged without the request URL (it holds the key) or the body.
func writeGifError(w http.ResponseWriter, r *http.Request, err error) {
	var busy *gif.BusyError
	switch {
	case errors.As(err, &busy):
		w.Header().Set("Retry-After", strconv.Itoa(int((busy.RetryAfter+time.Second-1)/time.Second)))
		writeError(w, http.StatusTooManyRequests, "gif_search_busy")
	case errors.Is(err, gif.ErrInvalidOffset):
		writeError(w, http.StatusBadRequest, "invalid offset")
	case errors.Is(err, gif.ErrDisabled):
		writeError(w, http.StatusServiceUnavailable, "gif_search_disabled")
	default:
		slog.WarnContext(r.Context(), "gif search failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "gif_search_unavailable")
	}
}

// resolveMessageGif turns a send request's gif_id into the GIF to store.
// It writes the error response and returns ok=false when the send must
// stop. An empty id means a text message (nil GIF).
func resolveMessageGif(w http.ResponseWriter, r *http.Request, gifs GifSource, flags featureflags.Checker, id string) (*store.MessageGif, bool) {
	if id == "" {
		return nil, true
	}
	if !gifsOn(gifs, flags) {
		writeError(w, http.StatusServiceUnavailable, "gif_search_disabled")
		return nil, false
	}
	g, err := gifs.Lookup(r.Context(), id)
	if errors.Is(err, gif.ErrNotFound) {
		// Only GIFs this service served can be sent, so the rating filter
		// and the CDN host check hold for every stored GIF.
		writeError(w, http.StatusBadRequest, "unknown gif")
		return nil, false
	}
	if err != nil {
		slog.WarnContext(r.Context(), "gif lookup failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "gif_search_unavailable")
		return nil, false
	}
	mg := store.MessageGif(g)
	return &mg, true
}

// messageBody is a send request: text in content or a GIF in gif_id, one of
// the two.
type messageBody struct {
	Content string `json:"content"`
	GifID   string `json:"gif_id"`
}

// MaxMessageRunes is the longest text message, in characters, a room or
// direct message takes. It matches maxLength in the send schemas and the
// frontend's CHAT_MESSAGE_MAX, which counts UTF-16 units (never fewer than
// characters), so anything the frontend sends fits.
const MaxMessageRunes = 500

// validate checks the one-of rule and the content bounds that the JSON
// schema also states; the handler checks again because tests run without the
// schema middleware, and because the schema cannot say "shows something".
// On success the content is trimmed, the form that is stored.
func (b *messageBody) validate() string {
	if b.Content != "" {
		if utf8.RuneCountInString(b.Content) > MaxMessageRunes {
			return "content is too long"
		}
		if blankText(b.Content) {
			return "content is blank"
		}
		b.Content = strings.TrimSpace(b.Content)
	}
	switch {
	case b.Content == "" && b.GifID == "":
		return "content is required"
	case b.Content != "" && b.GifID != "":
		return "send either content or gif_id"
	}
	return ""
}

// blankText reports whether s shows nothing: only whitespace and characters
// that render as nothing (format characters such as zero width spaces,
// joiners and bidi marks, variation selectors, the Hangul fillers, the
// Braille blank, the Mongolian vowel separator). It mirrors the frontend's
// sendableText, so a blank bubble cannot be sent around the client.
func blankText(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.In(r, unicode.Cf, unicode.Variation_Selector) {
			continue
		}
		switch r {
		case '\u115F', '\u1160', '\u180E', '\u2800', '\u3164', '\uFFA0':
			continue
		}
		return false
	}
	return true
}
