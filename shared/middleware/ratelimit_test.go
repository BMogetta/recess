package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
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

func statusHandler(code int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
	})
}

// markedHandler fails before any side effect: it marks the request
// refundable, then answers code.
func markedHandler(code int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		MarkRefundable(r)
		w.WriteHeader(code)
	})
}

func serveAs(h http.Handler, actor uuid.UUID) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/action", nil)
	req = req.WithContext(ContextWithPlayer(req.Context(), actor, "admin", RoleManager))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func bucketTokens(t *testing.T, mr *miniredis.Miniredis, actor uuid.UUID, action string) float64 {
	t.Helper()
	v := mr.HGet(actorBucketPrefix+action+":"+actor.String(), "t")
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		t.Fatalf("bucket tokens %q: %v", v, err)
	}
	return f
}

// The status code alone never refunds: a 5xx can follow a side effect.
func TestActorLimiter_UnmarkedServerErrorConsumes(t *testing.T) {
	for _, code := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			l, mr, _ := newActorLimiter(t)
			limit := ActorRateLimit{Action: "broadcast", Limit: 2, Per: time.Hour}
			actor := uuid.New()
			h := l.Middleware(limit)(statusHandler(code))
			for i := range 2 {
				if rec := serveAs(h, actor); rec.Code != code {
					t.Fatalf("request %d: got %d, want %d", i+1, rec.Code, code)
				}
			}
			if got := bucketTokens(t, mr, actor, "broadcast"); got != 0 {
				t.Fatalf("tokens after unmarked %d answers: %v, want 0", code, got)
			}
			if rec := serveAs(h, actor); rec.Code != http.StatusTooManyRequests {
				t.Fatalf("budget spent: got %d, want 429", rec.Code)
			}
		})
	}
}

// A failed attempt that already wrote its audit row (the broadcast shape:
// publish fails, the attempt is audited, then 503) consumes.
func TestActorLimiter_ServerErrorAfterSideEffectConsumes(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Action: "broadcast", Limit: 1, Per: time.Hour}
	actor := uuid.New()
	var audited int
	h := l.Middleware(limit)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		audited++ // side effect: the failed attempt is recorded, so no MarkRefundable
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	serveAs(h, actor)
	if rec := serveAs(h, actor); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("retry after an audited 503: got %d, want 429", rec.Code)
	}
	if audited != 1 || bucketTokens(t, mr, actor, "broadcast") != 0 {
		t.Fatalf("audited %d times, tokens %v; want 1 and 0", audited, bucketTokens(t, mr, actor, "broadcast"))
	}
}

// Marked and a server error: the token comes back.
func TestActorLimiter_MarkedServerErrorRefunds(t *testing.T) {
	for _, code := range []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			l, mr, _ := newActorLimiter(t)
			limit := ActorRateLimit{Action: "ban", Limit: 2, Per: time.Hour}
			actor := uuid.New()
			failing := l.Middleware(limit)(markedHandler(code))
			for i := range 5 {
				if rec := serveAs(failing, actor); rec.Code != code {
					t.Fatalf("request %d: got %d, want %d (never 429)", i+1, rec.Code, code)
				}
			}
			if got := bucketTokens(t, mr, actor, "ban"); got != 2 {
				t.Fatalf("tokens after marked %d answers: %v, want 2", code, got)
			}
		})
	}
}

// Marked but the answer is a success or a client error: consumed.
func TestActorLimiter_MarkedNonServerErrorConsumes(t *testing.T) {
	for _, code := range []int{http.StatusOK, http.StatusNoContent, http.StatusBadRequest, http.StatusNotFound, http.StatusConflict} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			l, mr, _ := newActorLimiter(t)
			limit := ActorRateLimit{Action: "ban", Limit: 1, Per: time.Hour}
			actor := uuid.New()
			serveAs(l.Middleware(limit)(markedHandler(code)), actor)
			if got := bucketTokens(t, mr, actor, "ban"); got != 0 {
				t.Fatalf("tokens after a marked %d: %v, want 0", code, got)
			}
		})
	}
}

// Client errors spend the budget.
func TestActorLimiter_ClientErrorsConsume(t *testing.T) {
	for _, code := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			l, mr, _ := newActorLimiter(t)
			limit := ActorRateLimit{Action: "ban", Limit: 2, Per: time.Hour}
			actor := uuid.New()
			h := l.Middleware(limit)(statusHandler(code))
			for i := range 2 {
				if rec := serveAs(h, actor); rec.Code != code {
					t.Fatalf("request %d: got %d, want %d", i+1, rec.Code, code)
				}
			}
			if got := bucketTokens(t, mr, actor, "ban"); got != 0 {
				t.Fatalf("tokens: %v, want 0", got)
			}
			if rec := serveAs(h, actor); rec.Code != http.StatusTooManyRequests {
				t.Fatalf("budget spent by %d answers: got %d, want 429", code, rec.Code)
			}
		})
	}
}

// A body written before a marked failure status is a 200: consumed.
func TestActorLimiter_ImplicitOKConsumes(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Action: "ban", Limit: 1, Per: time.Hour}
	actor := uuid.New()
	h := l.Middleware(limit)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
		MarkRefundable(r)
		w.WriteHeader(http.StatusInternalServerError) // superfluous: 200 already sent
	}))
	serveAs(h, actor)
	if got := bucketTokens(t, mr, actor, "ban"); got != 0 {
		t.Fatalf("tokens: %v, want 0", got)
	}
}

func servePanicking(t *testing.T, h http.Handler, actor uuid.UUID) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("panic must propagate to the recoverer")
		}
	}()
	serveAs(h, actor)
}

// A panic refunds only when the handler marked the request and had not
// answered with a success yet; it always propagates.
func TestActorLimiter_Panics(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    float64
	}{
		{"unmarked", func(http.ResponseWriter, *http.Request) { panic("boom") }, 0},
		{"marked", func(_ http.ResponseWriter, r *http.Request) { MarkRefundable(r); panic("boom") }, 1},
		{"marked after success", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
			MarkRefundable(r)
			panic("late failure")
		}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, mr, _ := newActorLimiter(t)
			limit := ActorRateLimit{Action: "ban", Limit: 1, Per: time.Hour}
			actor := uuid.New()
			servePanicking(t, l.Middleware(limit)(tc.handler), actor)
			if got := bucketTokens(t, mr, actor, "ban"); got != tc.want {
				t.Fatalf("tokens: %v, want %v", got, tc.want)
			}
		})
	}
}

// An informational 1xx is not the final status: a later marked 503 refunds.
func TestActorLimiter_InformationalThenServerError(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Action: "ban", Limit: 1, Per: time.Hour}
	actor := uuid.New()
	h := l.Middleware(limit)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		MarkRefundable(r)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	serveAs(h, actor)
	if got := bucketTokens(t, mr, actor, "ban"); got != 1 {
		t.Fatalf("tokens after 103 then marked 503: %v, want 1", got)
	}
}

// MarkRefundable outside a limited route is a no-op.
func TestMarkRefundable_WithoutLimiter(t *testing.T) {
	MarkRefundable(httptest.NewRequest(http.MethodPost, "/", nil))
}

func TestActorLimiter_RefundCappedAtCapacity(t *testing.T) {
	l, mr, now := newActorLimiter(t)
	ctx := context.Background()
	limit := ActorRateLimit{Action: "ban", Limit: 3, Per: time.Hour}
	actor := uuid.New()

	// No bucket yet: nothing to refund, and no bucket is created.
	if err := l.Refund(ctx, actor, limit); err != nil {
		t.Fatal(err)
	}
	if mr.Exists(actorBucketPrefix + "ban:" + actor.String()) {
		t.Fatal("refund must not create a bucket")
	}

	if ok, _, _ := l.Allow(ctx, actor, limit); !ok {
		t.Fatal("first request allowed")
	}
	for range 5 {
		if err := l.Refund(ctx, actor, limit); err != nil {
			t.Fatal(err)
		}
	}
	if got := bucketTokens(t, mr, actor, "ban"); got != 3 {
		t.Fatalf("tokens after extra refunds: %v, want capacity 3", got)
	}

	// The refund does not move the refill clock or let the refill overshoot.
	*now = now.Add(2 * time.Hour)
	for i := range 3 {
		if ok, _, _ := l.Allow(ctx, actor, limit); !ok {
			t.Fatalf("request %d after refill: refused", i+1)
		}
	}
	if ok, _, _ := l.Allow(ctx, actor, limit); ok {
		t.Fatal("refill must stop at capacity")
	}

	if err := l.Refund(ctx, actor, ActorRateLimit{Action: "ban", Limit: 0, Per: time.Hour}); err != nil {
		t.Fatalf("disabled limit refund: %v", err)
	}
}

func TestActorLimiter_RefundRedisDownStillAnswers(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Action: "ban", Limit: 1, Per: time.Hour}
	h := l.Middleware(limit)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mr.Close() // Redis goes away after the token was taken
		MarkRefundable(r)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	if rec := serveAs(h, uuid.New()); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want the handler's 503", rec.Code)
	}
}

func TestActorLimiter_ConcurrentRefunds(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Action: "ban", Limit: 5, Per: time.Hour}
	actor := uuid.New()
	failing := l.Middleware(limit)(markedHandler(http.StatusServiceUnavailable))
	ok := l.Middleware(limit)(okHandler())

	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() { serveAs(failing, actor) })
	}
	wg.Wait()
	if got := bucketTokens(t, mr, actor, "ban"); got != 5 {
		t.Fatalf("tokens after concurrent marked 503s: %v, want 5", got)
	}

	var passed atomic.Int64
	for range 40 {
		wg.Go(func() {
			if serveAs(ok, actor).Code == http.StatusOK {
				passed.Add(1)
			}
		})
		wg.Go(func() { serveAs(failing, actor) })
	}
	wg.Wait()
	// A 503 in flight can briefly hold a token that an OK request then
	// misses, so only successes spend the budget: tokens + successes = 5.
	if got, tokens := passed.Load(), bucketTokens(t, mr, actor, "ban"); got > 5 || float64(got)+tokens != 5 {
		t.Fatalf("successes %d + tokens %v, want 5", got, tokens)
	}
	for serveAs(ok, actor).Code == http.StatusOK {
		passed.Add(1)
	}
	if got := passed.Load(); got != 5 {
		t.Fatalf("successful requests: %d, want exactly the budget 5", got)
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
