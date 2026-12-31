package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

type adminRoute struct {
	method string
	path   string
	body   any
	owner  bool // owner-only; everything else needs manager
}

func adminRoutes(target uuid.UUID) []adminRoute {
	id := target.String()
	other := uuid.NewString()
	return []adminRoute{
		{http.MethodPost, "/api/v1/admin/players/" + id + "/ban", map[string]any{"reason": "x"}, false},
		{http.MethodDelete, "/api/v1/admin/bans/" + other, nil, false},
		{http.MethodGet, "/api/v1/admin/players/" + id + "/bans", nil, false},
		{http.MethodGet, "/api/v1/admin/reports", nil, false},
		{http.MethodGet, "/api/v1/admin/players/" + id + "/reports", nil, false},
		{http.MethodPut, "/api/v1/admin/reports/" + other + "/review", map[string]any{"resolution": "ok"}, false},
		{http.MethodPost, "/api/v1/admin/broadcast", map[string]any{"message": "hi"}, false},
		{http.MethodGet, "/api/v1/admin/allowed-emails", nil, false},
		{http.MethodPost, "/api/v1/admin/allowed-emails", map[string]any{"email": "a@example.com"}, false},
		{http.MethodDelete, "/api/v1/admin/allowed-emails/a@example.com", nil, false},
		{http.MethodGet, "/api/v1/admin/players", nil, false},
		{http.MethodGet, "/api/v1/admin/audit-logs", nil, false},
		{http.MethodGet, "/api/v1/admin/dead-letters", nil, false},
		{http.MethodPost, "/api/v1/admin/dead-letters/replay", map[string]any{"service": "user-service", "kind": "task", "source": "user", "id": "t1"}, false},
		{http.MethodPost, "/api/v1/admin/dead-letters/discard", map[string]any{"service": "user-service", "kind": "task", "source": "user", "id": "t1"}, false},
		{http.MethodPut, "/api/v1/admin/players/" + id + "/role", map[string]any{"role": "player"}, true},
	}
}

func doAs(t *testing.T, h http.Handler, rt adminRoute, callerID uuid.UUID, role string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if rt.body != nil {
		if err := json.NewEncoder(&buf).Encode(rt.body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(rt.method, rt.path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req = withAuth(req, callerID, role)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestAdminRoutes_RoleMatrix hits every admin route with each kind of
// caller. Bots sign in with their DB role (player); "bot" and "" cover a
// token whose role is not part of the hierarchy. A manager token whose
// player was since demoted or deleted must lose access at once instead of
// keeping it for the rest of the token lifetime.
func TestAdminRoutes_RoleMatrix(t *testing.T) {
	type caller struct {
		name    string
		jwtRole string
		dbRole  store.PlayerRole // "" = no players row
		manager bool             // expected access to manager routes
		owner   bool             // expected access to owner routes
	}
	callers := []caller{
		{"player", sharedmw.RolePlayer, store.RolePlayer, false, false},
		{"bot", sharedmw.RolePlayer, store.RolePlayer, false, false},
		{"unknown role", "bot", store.RolePlayer, false, false},
		{"empty role", "", store.RolePlayer, false, false},
		{"manager", sharedmw.RoleManager, store.RoleManager, true, false},
		{"owner", sharedmw.RoleOwner, store.RoleOwner, true, true},
		{"manager demoted to player", sharedmw.RoleManager, store.RolePlayer, false, false},
		{"owner demoted to manager", sharedmw.RoleOwner, store.RoleManager, true, false},
		{"manager without a row", sharedmw.RoleManager, "", false, false},
		{"soft-deleted manager", sharedmw.RoleManager, store.RoleManager, false, false},
	}

	for _, c := range callers {
		st := newMockStore()
		router := newTestRouter(st)
		target := st.addPlayer(store.RolePlayer)
		callerID := uuid.New()
		if c.dbRole != "" {
			callerID = st.addPlayer(c.dbRole)
		}
		if c.name == "bot" {
			st.markBot(callerID)
		}
		if c.name == "soft-deleted manager" {
			st.markDeleted(callerID)
		}
		for _, rt := range adminRoutes(target) {
			want := c.manager
			if rt.owner {
				want = c.owner
			}
			t.Run(c.name+" "+rt.method+" "+strings.TrimPrefix(rt.path, "/api/v1/admin/"), func(t *testing.T) {
				rec := doAs(t, router, rt, callerID, c.jwtRole)
				denied := rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized
				if want && denied {
					t.Fatalf("expected access, got %d: %s", rec.Code, rec.Body.String())
				}
				if !want && rec.Code != http.StatusForbidden {
					t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
				}
			})
		}
	}
}

// Maintenance mode lets admins through on admin routes only.
func TestIsAdminRoute(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/v1/admin/players/x/ban":    true,
		"/api/v1/admin/broadcast":        true,
		"/api/v1/admin/reports/x/review": true,
		"/api/v1/players/x/settings":     false,
		"/api/v1/players/x/report":       false,
		"/api/v1/administrator":          false,
	} {
		if got := IsAdminRoute(httptest.NewRequest(http.MethodPost, path, nil)); got != want {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
	}
}
