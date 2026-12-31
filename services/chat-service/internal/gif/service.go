package gif

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Redis keys (shared/redis-keymap.md, "GIF search").
const (
	budgetKey      = "gif:budget"
	searchPrefix   = "gif:search:"
	trendingPrefix = "gif:trending:"
	itemPrefix     = "gif:item:"
)

// budgetWindow is the window of the app-wide budget: GIPHY counts a key's
// calls per hour.
const budgetWindow = time.Hour

// MaxQueryRunes is the longest query sent to GIPHY (its limit for q).
const MaxQueryRunes = 50

// Config configures the GIF search.
type Config struct {
	// APIKey is the GIPHY API key; empty turns the feature off.
	APIKey string
	// BaseURL is GIPHY's API (DefaultBaseURL); tests point it at a fake.
	BaseURL string
	// HourlyBudget is the most GIPHY calls all replicas make in any hour.
	HourlyBudget int
	// CacheTTL is how long a results page is reused; 0 disables the cache.
	CacheTTL time.Duration
}

// Service serves GIF search and trending pages, with an app-wide call
// budget and a results cache in Redis, and resolves the GIFs it served for
// message sends.
type Service struct {
	cfg    Config
	client *client
	rdb    *redis.Client
	now    func() time.Time
}

// New returns the GIF search. With an empty APIKey it is disabled: Enabled
// is false and every call fails with ErrDisabled.
func New(cfg Config, rdb *redis.Client) *Service {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	s := &Service{cfg: cfg, rdb: rdb, now: time.Now}
	if cfg.APIKey != "" {
		s.client = newClient(cfg.BaseURL, cfg.APIKey)
	}
	return s
}

// ErrDisabled means no API key is configured.
var ErrDisabled = errors.New("gif search disabled")

// ErrNotFound means a message referenced a GIF this service has not served
// recently (or ever).
var ErrNotFound = errors.New("gif not found")

// ErrInvalidOffset means the offset is not a page boundary within MaxOffset.
var ErrInvalidOffset = errors.New("invalid offset")

// BusyError means the app-wide budget is spent; RetryAfter is when the next
// call frees up.
type BusyError struct{ RetryAfter time.Duration }

func (e *BusyError) Error() string { return "gif search budget exhausted" }

// Enabled reports whether an API key is configured.
func (s *Service) Enabled() bool { return s != nil && s.client != nil }

// NormalizeQuery lowercases, trims and collapses whitespace, and cuts the
// query to MaxQueryRunes, so equal searches share one cache entry.
func NormalizeQuery(q string) string {
	q = strings.ToLower(strings.Join(strings.Fields(q), " "))
	if r := []rune(q); len(r) > MaxQueryRunes {
		q = strings.TrimSpace(string(r[:MaxQueryRunes]))
	}
	return q
}

// NormalizeLang keeps the two languages the app ships; anything else is
// sent without a language.
func NormalizeLang(lang string) string {
	switch lang {
	case "en", "es":
		return lang
	}
	return ""
}

// Search returns a page of GIFs for q, or trending GIFs when q is empty.
// A cached page costs nothing; a miss spends one call of the hourly budget.
func (s *Service) Search(ctx context.Context, q, lang string, offset int) (Page, error) {
	if !s.Enabled() {
		return Page{}, ErrDisabled
	}
	if offset < 0 || offset > MaxOffset || offset%PageSize != 0 {
		return Page{}, ErrInvalidOffset
	}
	q = NormalizeQuery(q)
	lang = NormalizeLang(lang)
	key := cacheKey(q, lang, offset)

	if s.cfg.CacheTTL > 0 {
		raw, err := s.rdb.Get(ctx, key).Bytes()
		switch {
		case err == nil:
			var page Page
			if json.Unmarshal(raw, &page) == nil {
				return page, nil
			}
		case !errors.Is(err, redis.Nil):
			return Page{}, fmt.Errorf("gif cache read: %w", err)
		}
	}

	if err := s.take(ctx); err != nil {
		return Page{}, err
	}
	page, err := s.client.fetch(ctx, q, lang, offset)
	if err != nil {
		if errors.Is(err, ErrUpstreamLimited) {
			// GIPHY counts differently than we do (another deploy on the
			// same key, a clock edge): back off for a while.
			return Page{}, &BusyError{RetryAfter: time.Minute}
		}
		return Page{}, err
	}
	if err := s.remember(ctx, key, page); err != nil {
		// The call is spent: serve the page anyway. Its GIFs cannot be sent
		// until a later search stores them (Lookup answers not found).
		slog.WarnContext(ctx, "gif cache write failed", "error", err)
	}
	return page, nil
}

// Lookup returns a GIF this service served in a results page, so a message
// stores GIPHY's own URLs for an id that passed the rating filter, never
// URLs the client made up.
func (s *Service) Lookup(ctx context.Context, id string) (Gif, error) {
	if !s.Enabled() {
		return Gif{}, ErrDisabled
	}
	if !ValidID(id) {
		return Gif{}, ErrNotFound
	}
	raw, err := s.rdb.Get(ctx, itemPrefix+id).Bytes()
	if errors.Is(err, redis.Nil) {
		return Gif{}, ErrNotFound
	}
	if err != nil {
		return Gif{}, fmt.Errorf("gif item read: %w", err)
	}
	var g Gif
	if err := json.Unmarshal(raw, &g); err != nil || g.ID != id {
		return Gif{}, ErrNotFound
	}
	return g, nil
}

// itemTTL is how long a served GIF can still be sent: a day past the
// results page, so a picker left open still sends.
func (s *Service) itemTTL() time.Duration { return s.cfg.CacheTTL + 24*time.Hour }

// remember caches the page (when the cache is on) and every GIF in it.
func (s *Service) remember(ctx context.Context, key string, page Page) error {
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		if s.cfg.CacheTTL > 0 {
			raw, err := json.Marshal(page)
			if err != nil {
				return err
			}
			p.Set(ctx, key, raw, s.cfg.CacheTTL)
		}
		for _, g := range page.Items {
			raw, err := json.Marshal(g)
			if err != nil {
				return err
			}
			p.Set(ctx, itemPrefix+g.ID, raw, s.itemTTL())
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("gif cache write: %w", err)
	}
	return nil
}

// budgetScript is a sliding window log in a ZSET of call times (ms): it
// drops calls older than the window and records this one if fewer than
// limit remain. Returns 0 when allowed, else the ms until the oldest call
// leaves the window. Unlike a token bucket it never lets more than limit
// calls into any window, which is what GIPHY's hourly cap needs.
var budgetScript = redis.NewScript(`
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - window)
if redis.call('ZCARD', KEYS[1]) < limit then
  redis.call('ZADD', KEYS[1], now, ARGV[4])
  redis.call('PEXPIRE', KEYS[1], window)
  return 0
end
local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
local wait = tonumber(oldest[2]) + window - now
if wait < 1 then wait = 1 end
return wait
`)

// take spends one call of the app-wide budget. Without Redis it refuses:
// the budget cannot be proven, and going over GIPHY's cap blocks the key for
// everyone.
func (s *Service) take(ctx context.Context) error {
	if s.cfg.HourlyBudget <= 0 {
		return &BusyError{RetryAfter: budgetWindow}
	}
	now := s.now().UnixMilli()
	wait, err := budgetScript.Run(ctx, s.rdb, []string{budgetKey},
		now, budgetWindow.Milliseconds(), s.cfg.HourlyBudget, strconv.FormatInt(now, 10)+"-"+uuid.NewString(),
	).Int64()
	if err != nil {
		return fmt.Errorf("gif budget: %w", err)
	}
	if wait > 0 {
		return &BusyError{RetryAfter: time.Duration(wait) * time.Millisecond}
	}
	return nil
}

// cacheKey names a results page. The query is hashed: it is player input
// of any script, and the key only needs to tell queries apart.
func cacheKey(q, lang string, offset int) string {
	if q == "" {
		return fmt.Sprintf("%s%s:%d", trendingPrefix, Rating, offset)
	}
	sum := sha256.Sum256([]byte(q))
	if lang == "" {
		lang = "any"
	}
	return fmt.Sprintf("%s%s:%s:%d:%s", searchPrefix, Rating, lang, offset, hex.EncodeToString(sum[:16]))
}
