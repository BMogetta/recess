package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/redis/go-redis/v9"
)

func newActorLimiter(t *testing.T) (*ActorLimiter, *miniredis.Miniredis, *time.Time) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	l := NewActorLimiter(rdb, "test-service")
	now := time.Unix(1_700_000_000, 0)
	l.now = func() time.Time { return now }
	return l, mr, &now
}

func TestActorLimiter_TokenBucket(t *testing.T) {
	l, mr, now := newActorLimiter(t)
	ctx := context.Background()
	limit := ActorRateLimit{Action: "ban", Limit: 3, Per: time.Hour}
	alice, bob := uuid.New(), uuid.New()

	for i := range 3 {
		if ok, _, err := l.Allow(ctx, alice, limit); err != nil || !ok {
			t.Fatalf("request %d: ok=%v err=%v, want allowed", i+1, ok, err)
		}
	}
	ok, wait, err := l.Allow(ctx, alice, limit)
	if err != nil || ok {
		t.Fatalf("4th request: ok=%v err=%v, want refused", ok, err)
	}
	if wait <= 0 || wait > 20*time.Minute {
		t.Fatalf("wait %v, want about 20m (one token per 20m)", wait)
	}
	if ok, _, _ := l.Allow(ctx, bob, limit); !ok {
		t.Fatal("another actor has their own bucket")
	}
	if ttl := mr.TTL(actorBucketPrefix + "ban:" + alice.String()); ttl <= 0 || ttl > time.Hour {
		t.Fatalf("bucket TTL %v, want at most the window", ttl)
	}

	*now = now.Add(20 * time.Minute)
	if ok, _, _ := l.Allow(ctx, alice, limit); !ok {
		t.Fatal("one token refills after Per/Limit")
	}
	if ok, _, _ := l.Allow(ctx, alice, limit); ok {
		t.Fatal("only one token refilled")
	}
}

func TestActorLimiter_DisabledLimit(t *testing.T) {
	l, _, _ := newActorLimiter(t)
	for range 10 {
		if ok, _, _ := l.Allow(context.Background(), uuid.New(), ActorRateLimit{Action: "x", Limit: 0, Per: time.Hour}); !ok {
			t.Fatal("a limit of 0 disables the limiter")
		}
	}
}

func TestActorLimiter_Middleware(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Action: "broadcast", Limit: 1, Per: time.Hour}
	h := l.Middleware(limit)(okHandler())
	actor := uuid.New()
	serve := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/broadcast", nil)
		req = req.WithContext(ContextWithPlayer(req.Context(), actor, "admin", RoleManager))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	before := rateLimitedCount(t)

	if rec := serve(); rec.Code != http.StatusOK {
		t.Fatalf("first request: got %d, want 200", rec.Code)
	}
	rec := serve()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: got %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("429 must carry Retry-After")
	}
	if got := rateLimitedCount(t) - before; got != 1 {
		t.Errorf("rate-limited counter grew by %v, want 1", got)
	}

	// Redis down: the request goes through.
	mr.Close()
	if rec := serve(); rec.Code != http.StatusOK {
		t.Fatalf("limiter unavailable: got %d, want 200", rec.Code)
	}
}

// Series exist at zero from the start, so the first burst of refusals is an
// increase the alert can see.
func TestNewActorLimiter_InitializesSeries(t *testing.T) {
	_ = NewActorLimiter(nil, "init-service")
	var m dto.Metric
	if err := adminActionRateLimited.WithLabelValues("init-service", AdminActionBan).Write(&m); err != nil {
		t.Fatal(err)
	}
	ch := make(chan prometheus.Metric, 64)
	adminActionRateLimited.Collect(ch)
	close(ch)
	found := 0
	for metric := range ch {
		var d dto.Metric
		_ = metric.Write(&d)
		for _, l := range d.GetLabel() {
			if l.GetName() == "service" && l.GetValue() == "init-service" {
				found++
			}
		}
	}
	if found != len(DefaultAdminRateLimits) {
		t.Fatalf("expected %d pre-initialized series, got %d", len(DefaultAdminRateLimits), found)
	}
}

func TestAdminRateLimit_FromEnv(t *testing.T) {
	if got := AdminRateLimit(AdminActionBroadcast); got.Limit != 5 || got.Per != time.Hour {
		t.Fatalf("default broadcast limit: got %+v", got)
	}
	t.Setenv("ADMIN_RATE_LIMIT_BAN_PER_HOUR", "100")
	if got := AdminRateLimit(AdminActionBan); got.Limit != 100 {
		t.Fatalf("env override: got %+v", got)
	}
}

func TestActorLimiter_NilMiddlewareIsNoop(t *testing.T) {
	var l *ActorLimiter
	h := l.Middleware(ActorRateLimit{Action: "ban", Limit: 1, Per: time.Hour})(okHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("nil limiter: got %d", rec.Code)
	}
}

func rateLimitedCount(t *testing.T) float64 {
	t.Helper()
	var m dto.Metric
	if err := adminActionRateLimited.WithLabelValues("test-service", "broadcast").Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}
