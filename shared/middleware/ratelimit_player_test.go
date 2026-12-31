package middleware

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	dto "github.com/prometheus/client_model/go"
)

func TestPlayerRateLimit_Defaults(t *testing.T) {
	for action, def := range DefaultPlayerRateLimits {
		got := PlayerRateLimit(action)
		if got.Scope != ScopePlayer || got.Action != action || got.Limit != def.Limit || got.Per != def.Per {
			t.Errorf("PlayerRateLimit(%q) = %+v, want %+v", action, got, def)
		}
		if def.Limit <= 0 || def.Per <= 0 {
			t.Errorf("%q: default budget must be positive, got %+v", action, def)
		}
	}
}

func TestPlayerRateLimit_FromEnv(t *testing.T) {
	t.Setenv("PLAYER_RATE_LIMIT_FRIEND_REQUEST", "3")
	if got := PlayerRateLimit(PlayerActionFriendRequest); got.Limit != 3 || got.Per != time.Hour {
		t.Fatalf("env override: got %+v", got)
	}
}

func TestPlayerRateLimit_Off(t *testing.T) {
	t.Setenv(PlayerRateLimitsEnv, "off")
	t.Setenv("PLAYER_RATE_LIMIT_DM", "5")
	if got := PlayerRateLimit(PlayerActionDM); got.Limit != 0 {
		t.Fatalf("PLAYER_RATE_LIMITS=off must disable every limit, got %+v", got)
	}
}

func TestPlayerRateLimit_UnknownActionPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("unknown action must panic")
		}
	}()
	PlayerRateLimit("no_such_action")
}

// Player budgets live under rl:player:, apart from admin budgets with the
// same action name, and answer 429 with Retry-After once spent.
func TestActorLimiter_PlayerScope(t *testing.T) {
	l, mr, _ := newActorLimiter(t)
	limit := ActorRateLimit{Scope: ScopePlayer, Action: PlayerActionReport, Limit: 1, Per: time.Hour}
	h := l.Middleware(limit)(okHandler())
	player := uuid.New()
	serve := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/players/x/report", nil)
		req = req.WithContext(ContextWithPlayer(req.Context(), player, "p", RolePlayer))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	count := func() float64 {
		var m dto.Metric
		if err := playerActionRateLimited.WithLabelValues("test-service", PlayerActionReport).Write(&m); err != nil {
			t.Fatal(err)
		}
		return m.GetCounter().GetValue()
	}
	before := count()

	if rec := serve(); rec.Code != http.StatusOK {
		t.Fatalf("first request: got %d, want 200", rec.Code)
	}
	if !mr.Exists(playerBucketPrefix + PlayerActionReport + ":" + player.String()) {
		t.Fatalf("player bucket missing; keys: %v", mr.Keys())
	}
	if mr.Exists(actorBucketPrefix + PlayerActionReport + ":" + player.String()) {
		t.Fatal("a player limit must not write the admin namespace")
	}
	rec := serve()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: got %d, want 429", rec.Code)
	}
	if s, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || s <= 0 {
		t.Errorf("Retry-After = %q, want a positive number of seconds", rec.Header().Get("Retry-After"))
	}
	if got := count() - before; got != 1 {
		t.Errorf("player rate-limited counter grew by %v, want 1", got)
	}
}

func TestIsRateLimiter(t *testing.T) {
	var nilLimiter *ActorLimiter
	if !IsRateLimiter(nilLimiter.Middleware(PlayerRateLimit(PlayerActionDM))) {
		t.Error("a nil limiter's middleware must still be recognized (routers are built without Redis in tests)")
	}
	l, _, _ := newActorLimiter(t)
	if !IsRateLimiter(l.Middleware(AdminRateLimit(AdminActionBan))) {
		t.Error("admin limiter middleware not recognized")
	}
	passthrough := func(next http.Handler) http.Handler { return next }
	if IsRateLimiter(passthrough) || IsRateLimiter(MaxBodySize(1024)) {
		t.Error("other middleware recognized as a rate limiter")
	}
}

func TestRoutesWithoutRateLimit(t *testing.T) {
	var l *ActorLimiter
	limited := l.Middleware(PlayerRateLimit(PlayerActionRoom))
	other := func(next http.Handler) http.Handler { return next }
	mws := func(m ...func(http.Handler) http.Handler) []func(http.Handler) http.Handler { return m }
	var routes RouteList
	for _, rt := range []Route{
		{Method: http.MethodGet, Pattern: "/rooms"},
		{Method: http.MethodPost, Pattern: "/rooms", Middlewares: mws(other, limited)},
		{Method: http.MethodPost, Pattern: "/rooms/{id}/start", Middlewares: mws(other)},
		{Method: http.MethodPut, Pattern: "/settings"},
		{Method: http.MethodPatch, Pattern: "/profile"},
		{Method: http.MethodDelete, Pattern: "/rooms/{id}"},
	} {
		if err := routes.Add(rt.Method, rt.Pattern, nil, rt.Middlewares...); err != nil {
			t.Fatal(err)
		}
	}
	exempt := map[string]string{"DELETE /rooms/{id}": "test", "POST /gone": "test", "POST /rooms": "test"}

	missing, stale := RoutesWithoutRateLimit(routes, exempt)

	wantMissing := []string{"PATCH /profile", "POST /rooms/{id}/start", "PUT /settings"}
	if !slices.Equal(missing, wantMissing) {
		t.Errorf("missing = %v, want %v", missing, wantMissing)
	}
	// "POST /rooms" is limited, so exempting it is stale too.
	wantStale := []string{"POST /gone", "POST /rooms"}
	if !slices.Equal(stale, wantStale) {
		t.Errorf("stale = %v, want %v", stale, wantStale)
	}
}
