package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

func TestIssueBan(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	target := st.addPlayer(store.RolePlayer)
	reason := "cheating"

	path := fmt.Sprintf("/api/v1/admin/players/%s/ban", target)
	rec := postJSONAs(t, router, path, manager, sharedmw.RoleManager, map[string]any{
		"reason": reason,
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	bans, _ := st.ListBans(context.Background(), target)
	if len(bans) != 1 {
		t.Fatalf("expected 1 ban, got %d", len(bans))
	}
	if bans[0].BannedBy != manager {
		t.Fatalf("expected banned_by=%s, got %s", manager, bans[0].BannedBy)
	}
}

func TestIssueBan_Unauthorized(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	target := uuid.New()

	path := fmt.Sprintf("/api/v1/admin/players/%s/ban", target)
	rec := postJSONAs(t, router, path, player, sharedmw.RolePlayer, map[string]any{
		"reason": "trolling",
	})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLiftBan(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	target := st.addPlayer(store.RolePlayer)

	// Issue a ban first.
	issuePath := fmt.Sprintf("/api/v1/admin/players/%s/ban", target)
	postJSONAs(t, router, issuePath, manager, sharedmw.RoleManager, map[string]any{
		"reason": "testing",
	})

	bans, _ := st.ListBans(context.Background(), target)
	if len(bans) == 0 {
		t.Fatal("expected ban to exist")
	}

	liftPath := fmt.Sprintf("/api/v1/admin/bans/%s", bans[0].ID)
	rec := deleteBodyAs(t, router, liftPath, manager, sharedmw.RoleManager, map[string]any{"reason": "appeal accepted"})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify ban was lifted.
	bans, _ = st.ListBans(context.Background(), target)
	if bans[0].LiftedAt == nil {
		t.Fatal("expected ban to be lifted")
	}
	if *bans[0].LiftedBy != manager {
		t.Fatalf("expected lifted_by=%s, got %s", manager, *bans[0].LiftedBy)
	}
}

func TestLiftBan_NotFound(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	fakeBanID := uuid.New()

	liftPath := fmt.Sprintf("/api/v1/admin/bans/%s", fakeBanID)
	rec := deleteBodyAs(t, router, liftPath, manager, sharedmw.RoleManager, map[string]any{"reason": "appeal accepted"})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// A caller may only ban players whose role is strictly lower than their own.
// Owners can never be banned and nobody can ban themselves.
func TestIssueBan_RoleHierarchy(t *testing.T) {
	cases := []struct {
		name       string
		callerRole store.PlayerRole
		targetRole store.PlayerRole
		self       bool
		want       int
	}{
		{"manager bans player", store.RoleManager, store.RolePlayer, false, http.StatusCreated},
		{"manager bans manager", store.RoleManager, store.RoleManager, false, http.StatusForbidden},
		{"manager bans owner", store.RoleManager, store.RoleOwner, false, http.StatusForbidden},
		{"owner bans manager", store.RoleOwner, store.RoleManager, false, http.StatusCreated},
		{"owner bans owner", store.RoleOwner, store.RoleOwner, false, http.StatusForbidden},
		{"manager bans self", store.RoleManager, store.RoleManager, true, http.StatusForbidden},
		{"owner bans self", store.RoleOwner, store.RoleOwner, true, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			router := newTestRouter(st)
			caller := st.addPlayer(tc.callerRole)
			target := caller
			if !tc.self {
				target = st.addPlayer(tc.targetRole)
			}

			path := fmt.Sprintf("/api/v1/admin/players/%s/ban", target)
			rec := postJSONAs(t, router, path, caller, string(tc.callerRole), map[string]any{"reason": "x"})

			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
			bans, _ := st.ListBans(context.Background(), target)
			if tc.want != http.StatusCreated && len(bans) != 0 {
				t.Fatalf("ban was stored despite %d", rec.Code)
			}
		})
	}
}

func TestIssueBan_UnknownTarget(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)

	path := fmt.Sprintf("/api/v1/admin/players/%s/ban", uuid.New())
	rec := postJSONAs(t, router, path, manager, sharedmw.RoleManager, map[string]any{"reason": "x"})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// A manager must not lift a ban on a peer or an owner (for example one an
// owner issued against a manager).
func TestLiftBan_RoleHierarchy(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	owner := st.addPlayer(store.RoleOwner)
	manager := st.addPlayer(store.RoleManager)
	otherManager := st.addPlayer(store.RoleManager)

	ban, _ := st.IssueBan(context.Background(), store.IssueBanParams{PlayerID: otherManager, BannedBy: owner}, store.AuditEntry{})

	rec := deleteBodyAs(t, router, fmt.Sprintf("/api/v1/admin/bans/%s", ban.ID), manager, sharedmw.RoleManager, map[string]any{"reason": "appeal accepted"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = deleteBodyAs(t, router, fmt.Sprintf("/api/v1/admin/bans/%s", ban.ID), owner, sharedmw.RoleOwner, map[string]any{"reason": "appeal accepted"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("owner lift: expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

// A ban that already expired is a no-op as a ban but would still publish
// player.banned and revoke every session of the target.
func TestIssueBan_RejectsPastExpiry(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)
	target := st.addPlayer(store.RolePlayer)

	rec := postJSONAs(t, router, fmt.Sprintf("/api/v1/admin/players/%s/ban", target), manager, sharedmw.RoleManager, map[string]any{
		"reason":     "spam",
		"expires_at": time.Now().Add(-time.Minute).Format(time.RFC3339),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.bans) != 0 {
		t.Fatalf("expected no ban, got %d", len(st.bans))
	}
}

func TestModerationText_LengthLimits(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)
	target := st.addPlayer(store.RolePlayer)
	long := strings.Repeat("x", maxReasonLen+1)

	rec := postJSONAs(t, router, fmt.Sprintf("/api/v1/admin/players/%s/ban", target), manager, sharedmw.RoleManager, map[string]any{"reason": long})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ban reason: expected 400, got %d", rec.Code)
	}
	rec = putJSONAs(t, router, fmt.Sprintf("/api/v1/admin/reports/%s/review", uuid.New()), manager, sharedmw.RoleManager, map[string]any{"resolution": long})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("resolution: expected 400, got %d", rec.Code)
	}
	rec = postJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/report", target), target, sharedmw.RolePlayer, map[string]any{
		"reported_id": manager.String(), "reason": long,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("report reason: expected 400, got %d", rec.Code)
	}
}

func TestListBans_EmptyIsArray(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)

	rec := getJSONAs(t, router, fmt.Sprintf("/api/v1/admin/players/%s/bans", uuid.New()), manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("expected [], got %s", got)
	}
}
