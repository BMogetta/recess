package gif

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

const testKey = "test-key-not-real"

// fakeGiphy stands in for api.giphy.com: tests never call the real API.
type fakeGiphy struct {
	srv   *httptest.Server
	calls atomic.Int64
	last  atomic.Value // url.Values of the last request
	paths atomic.Value // path of the last request

	// The handler runs on the server's goroutine: guard what tests change.
	mu     sync.Mutex
	status int
	body   func(r *http.Request) any
}

func (f *fakeGiphy) setStatus(code int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = code
}

func (f *fakeGiphy) setBody(body func(r *http.Request) any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.body = body
}

func newFakeGiphy(t *testing.T) *fakeGiphy {
	t.Helper()
	f := &fakeGiphy{status: http.StatusOK}
	f.body = func(r *http.Request) any { return giphyBody(3, 100, offsetOf(r)) }
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		f.last.Store(r.URL.Query())
		f.paths.Store(r.URL.Path)
		f.mu.Lock()
		status, body := f.status, f.body
		f.mu.Unlock()
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"upstream body that must not be logged"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(body(r))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func offsetOf(r *http.Request) int {
	var n int
	_, _ = fmt.Sscan(r.URL.Query().Get("offset"), &n)
	return n
}

func item(id, host string) map[string]any {
	return map[string]any{
		"id":    id,
		"title": "GIF " + id,
		"images": map[string]any{
			"fixed_width": map[string]any{
				"url":    "https://" + host + "/media/" + id + "/200w.gif",
				"webp":   "https://" + host + "/media/" + id + "/200w.webp?cid=x&rid=200w.webp",
				"width":  "200",
				"height": "150",
			},
			"fixed_width_still": map[string]any{
				"url":    "https://" + host + "/media/" + id + "/200w_s.gif",
				"width":  "200",
				"height": "150",
			},
		},
	}
}

func giphyBody(count, total, offset int) map[string]any {
	data := make([]map[string]any, 0, count)
	for i := range count {
		data = append(data, item(fmt.Sprintf("abc%d", offset+i), "media1.giphy.com"))
	}
	return map[string]any{
		"data":       data,
		"pagination": map[string]any{"total_count": total, "count": count, "offset": offset},
		"meta":       map[string]any{"status": 200},
	}
}

func newTestService(t *testing.T, f *fakeGiphy, cfg Config) (*Service, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	if cfg.APIKey == "" {
		cfg.APIKey = testKey
	}
	if f != nil {
		cfg.BaseURL = f.srv.URL
	}
	if cfg.HourlyBudget == 0 {
		cfg.HourlyBudget = 90
	}
	return New(cfg, rdb), mr
}

func TestService_DisabledWithoutKey(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	s := New(Config{HourlyBudget: 90}, rdb)
	if s.Enabled() {
		t.Fatal("Enabled() = true without a key")
	}
	if _, err := s.Search(context.Background(), "cat", "en", 0); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Search err = %v, want ErrDisabled", err)
	}
	if _, err := s.Lookup(context.Background(), "abc"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Lookup err = %v, want ErrDisabled", err)
	}
	var nilSvc *Service
	if nilSvc.Enabled() {
		t.Fatal("nil service reports enabled")
	}
}

func TestService_SearchSendsRatingAndCachesByNormalizedQuery(t *testing.T) {
	f := newFakeGiphy(t)
	s, _ := newTestService(t, f, Config{CacheTTL: time.Hour})
	ctx := context.Background()

	page, err := s.Search(ctx, "  Happy   DANCE ", "es", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(page.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(page.Items))
	}
	q := f.last.Load().(interface{ Get(string) string })
	if got := f.paths.Load(); got != "/v1/gifs/search" {
		t.Errorf("path = %v, want /v1/gifs/search", got)
	}
	for k, want := range map[string]string{"q": "happy dance", "rating": "pg", "lang": "es", "limit": "24", "offset": "0", "api_key": testKey} {
		if got := q.Get(k); got != want {
			t.Errorf("param %s = %q, want %q", k, got, want)
		}
	}
	g := page.Items[0]
	if g.URL != "https://media1.giphy.com/media/abc0/200w.webp?cid=x&rid=200w.webp" {
		t.Errorf("URL = %q: want the webp rendition, unmodified", g.URL)
	}
	if g.StillURL != "https://media1.giphy.com/media/abc0/200w_s.gif" || g.Width != 200 || g.Height != 150 {
		t.Errorf("gif = %+v", g)
	}

	// Same query in other spacing and case: served from the cache.
	if _, err := s.Search(ctx, "happy dance", "es", 0); err != nil {
		t.Fatalf("Search again: %v", err)
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1 (second search cached)", n)
	}
	// Another language is another entry.
	if _, err := s.Search(ctx, "happy dance", "en", 0); err != nil {
		t.Fatalf("Search en: %v", err)
	}
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("upstream calls = %d, want 2", n)
	}
}

func TestService_EmptyQueryIsTrendingAndCached(t *testing.T) {
	f := newFakeGiphy(t)
	s, mr := newTestService(t, f, Config{CacheTTL: time.Hour})
	ctx := context.Background()
	if _, err := s.Search(ctx, "   ", "en", 0); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if got := f.paths.Load(); got != "/v1/gifs/trending" {
		t.Fatalf("path = %v, want trending", got)
	}
	if !mr.Exists("gif:trending:pg:0") {
		t.Fatalf("trending page not cached; keys %v", mr.Keys())
	}
	if ttl := mr.TTL("gif:trending:pg:0"); ttl != time.Hour {
		t.Errorf("TTL = %v, want 1h", ttl)
	}
	if _, err := s.Search(ctx, "", "es", 0); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1", n)
	}
}

func TestService_CacheOffCallsEveryTime(t *testing.T) {
	f := newFakeGiphy(t)
	s, _ := newTestService(t, f, Config{CacheTTL: 0})
	for range 2 {
		if _, err := s.Search(context.Background(), "cat", "", 0); err != nil {
			t.Fatalf("Search: %v", err)
		}
	}
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("upstream calls = %d, want 2 with the cache off", n)
	}
}

func TestService_GlobalBudgetSlidingWindow(t *testing.T) {
	f := newFakeGiphy(t)
	s, _ := newTestService(t, f, Config{CacheTTL: time.Hour, HourlyBudget: 2})
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	ctx := context.Background()

	for _, q := range []string{"a", "b"} {
		if _, err := s.Search(ctx, q, "", 0); err != nil {
			t.Fatalf("Search %s: %v", q, err)
		}
		now = now.Add(10 * time.Minute)
	}
	_, err := s.Search(ctx, "c", "", 0)
	var busy *BusyError
	if !errors.As(err, &busy) {
		t.Fatalf("third search err = %v, want BusyError", err)
	}
	// The first call (12:00) leaves the window at 13:00; it is 12:20.
	if busy.RetryAfter != 40*time.Minute {
		t.Errorf("RetryAfter = %v, want 40m", busy.RetryAfter)
	}
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("upstream calls = %d, want 2", n)
	}
	// Cached pages still serve while the budget is spent.
	if _, err := s.Search(ctx, "a", "", 0); err != nil {
		t.Fatalf("cached search while busy: %v", err)
	}
	// One hour after the first call, one call frees up.
	now = time.Date(2026, 12, 31, 13, 0, 0, 1e6, time.UTC)
	if _, err := s.Search(ctx, "c", "", 0); err != nil {
		t.Fatalf("search after window: %v", err)
	}
	if _, err := s.Search(ctx, "d", "", 0); !errors.As(err, &busy) {
		t.Fatalf("search d err = %v, want BusyError", err)
	}
}

func TestService_BudgetSharedAcrossReplicas(t *testing.T) {
	f := newFakeGiphy(t)
	a, mr := newTestService(t, f, Config{HourlyBudget: 1})
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	b := New(Config{APIKey: testKey, BaseURL: f.srv.URL, HourlyBudget: 1}, rdb)
	if _, err := a.Search(context.Background(), "x", "", 0); err != nil {
		t.Fatalf("replica a: %v", err)
	}
	var busy *BusyError
	if _, err := b.Search(context.Background(), "y", "", 0); !errors.As(err, &busy) {
		t.Fatalf("replica b err = %v, want BusyError", err)
	}
}

func TestService_UpstreamErrorsHideKeyAndBody(t *testing.T) {
	f := newFakeGiphy(t)
	s, _ := newTestService(t, f, Config{})
	ctx := context.Background()

	f.setStatus(http.StatusTooManyRequests)
	var busy *BusyError
	if _, err := s.Search(ctx, "a", "", 0); !errors.As(err, &busy) {
		t.Fatalf("429 err = %v, want BusyError", err)
	}

	f.setStatus(http.StatusForbidden)
	_, err := s.Search(ctx, "b", "", 0)
	if !errors.Is(err, ErrUpstream) {
		t.Fatalf("403 err = %v, want ErrUpstream", err)
	}
	if strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "must not be logged") {
		t.Fatalf("error leaks key or body: %v", err)
	}

	// Transport error: net/http's *url.Error would repeat the URL with the key.
	f.srv.Close()
	_, err = s.Search(ctx, "c", "", 0)
	if !errors.Is(err, ErrUpstream) {
		t.Fatalf("closed server err = %v, want ErrUpstream", err)
	}
	if strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "api_key") {
		t.Fatalf("transport error leaks the request URL: %v", err)
	}
}

func TestService_DropsResultsOutsideTheMediaCDN(t *testing.T) {
	f := newFakeGiphy(t)
	f.setBody(func(*http.Request) any {
		bad := item("evil", "tracker.example.com")
		noSize := item("nosize", "media.giphy.com")
		noSize["images"].(map[string]any)["fixed_width"].(map[string]any)["width"] = ""
		return map[string]any{
			"data": []map[string]any{
				item("ok1", "media.giphy.com"),
				item("ok2", "i.giphy.com"),
				bad,
				item("bad-id!", "media2.giphy.com"),
				item("sub", "media.giphy.com.evil.com"),
				noSize,
			},
			"pagination": map[string]any{"total_count": 6, "count": 6, "offset": 0},
		}
	})
	s, _ := newTestService(t, f, Config{})
	page, err := s.Search(context.Background(), "x", "", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	var ids []string
	for _, g := range page.Items {
		ids = append(ids, g.ID)
	}
	if strings.Join(ids, ",") != "ok1,ok2" {
		t.Fatalf("ids = %v, want ok1,ok2", ids)
	}
}

func TestService_PaginationAndOffsets(t *testing.T) {
	f := newFakeGiphy(t)
	f.setBody(func(r *http.Request) any { return giphyBody(PageSize, 1000, offsetOf(r)) })
	s, _ := newTestService(t, f, Config{})
	ctx := context.Background()

	page, err := s.Search(ctx, "x", "", 0)
	if err != nil || page.NextOffset == nil || *page.NextOffset != PageSize {
		t.Fatalf("first page next = %v, err %v", page.NextOffset, err)
	}
	page, err = s.Search(ctx, "x", "", MaxOffset)
	if err != nil || page.NextOffset != nil {
		t.Fatalf("last page next = %v, err %v; want none past MaxOffset", page.NextOffset, err)
	}
	for _, off := range []int{-PageSize, 5, MaxOffset + PageSize} {
		if _, err := s.Search(ctx, "x", "", off); !errors.Is(err, ErrInvalidOffset) {
			t.Errorf("offset %d err = %v, want ErrInvalidOffset", off, err)
		}
	}

	// A short page that is not the last one still points at the next page
	// boundary, never at offset+count.
	f.setBody(func(r *http.Request) any { return giphyBody(PageSize-1, 1000, offsetOf(r)) })
	page, err = s.Search(ctx, "short", "", PageSize)
	if err != nil || page.NextOffset == nil || *page.NextOffset != 2*PageSize {
		t.Fatalf("short page next = %v, err %v; want %d", page.NextOffset, err, 2*PageSize)
	}

	f.setBody(func(r *http.Request) any { return giphyBody(3, 3, 0) })
	page, err = s.Search(ctx, "few", "", 0)
	if err != nil || page.NextOffset != nil {
		t.Fatalf("short result next = %v, err %v", page.NextOffset, err)
	}
}

func TestService_LookupOnlyServedGifs(t *testing.T) {
	f := newFakeGiphy(t)
	s, mr := newTestService(t, f, Config{CacheTTL: time.Hour})
	ctx := context.Background()
	if _, err := s.Lookup(ctx, "abc0"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Lookup before search err = %v, want ErrNotFound", err)
	}
	if _, err := s.Search(ctx, "x", "", 0); err != nil {
		t.Fatalf("Search: %v", err)
	}
	g, err := s.Lookup(ctx, "abc0")
	if err != nil || g.ID != "abc0" || !strings.HasPrefix(g.URL, "https://media1.giphy.com/") {
		t.Fatalf("Lookup = %+v, %v", g, err)
	}
	if ttl := mr.TTL("gif:item:abc0"); ttl != 25*time.Hour {
		t.Errorf("item TTL = %v, want 25h", ttl)
	}
	for _, id := range []string{"nope", "../x", ""} {
		if _, err := s.Lookup(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Lookup(%q) err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestNormalizeQuery(t *testing.T) {
	long := strings.Repeat("ñ", 60)
	cases := map[string]string{
		"  Hello   World ": "hello world",
		"":                 "",
		long:               strings.Repeat("ñ", MaxQueryRunes),
	}
	for in, want := range cases {
		if got := NormalizeQuery(in); got != want {
			t.Errorf("NormalizeQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCacheKeyHashesQuery(t *testing.T) {
	k := cacheKey("secret words", "en", 24)
	if strings.Contains(k, "secret") {
		t.Fatalf("cache key %q holds the raw query", k)
	}
	if !strings.HasPrefix(k, "gif:search:pg:en:24:") {
		t.Fatalf("cache key = %q", k)
	}
}
