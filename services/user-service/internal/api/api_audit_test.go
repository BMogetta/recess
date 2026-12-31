package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	sharedmw "github.com/recess/shared/middleware"
)

// Every admin write leaves one audit row naming the actor, the target, the
// action and, where the action takes one, the reason.
func TestAdminActions_WriteAuditRecord(t *testing.T) {
	type setup struct {
		st     *mockStore
		router http.Handler
		owner  uuid.UUID
		target uuid.UUID
	}
	cases := []struct {
		name       string
		do         func(t *testing.T, s setup) (*httptest.ResponseRecorder, string)
		action     string
		targetType string
		reason     string
	}{
		{
			name: "ban", action: audit.ActionBanIssued, targetType: "player", reason: "cheating",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				return postJSONAs(t, s.router, fmt.Sprintf("/api/v1/admin/players/%s/ban", s.target), s.owner, sharedmw.RoleOwner,
					map[string]any{"reason": "  cheating  "}), s.target.String()
			},
		},
		{
			name: "unban", action: audit.ActionBanLifted, targetType: "player", reason: "appeal accepted",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				ban, _ := s.st.IssueBan(context.Background(), store.IssueBanParams{PlayerID: s.target, BannedBy: s.owner}, store.AuditEntry{})
				s.st.auditLogs = nil
				return deleteBodyAs(t, s.router, fmt.Sprintf("/api/v1/admin/bans/%s", ban.ID), s.owner, sharedmw.RoleOwner,
					map[string]any{"reason": "appeal accepted"}), s.target.String()
			},
		},
		{
			name: "report review", action: audit.ActionReportReviewed, targetType: "report", reason: "warned",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				rpt, _ := s.st.CreateReport(context.Background(), store.CreateReportParams{ReporterID: s.owner, ReportedID: s.target, Reason: "spam"})
				return putJSONAs(t, s.router, fmt.Sprintf("/api/v1/admin/reports/%s/review", rpt.ID), s.owner, sharedmw.RoleOwner,
					map[string]any{"resolution": "warned"}), rpt.ID.String()
			},
		},
		{
			name: "role change", action: audit.ActionRoleChanged, targetType: "player", reason: "runs tournaments",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				return putJSONAs(t, s.router, fmt.Sprintf("/api/v1/admin/players/%s/role", s.target), s.owner, sharedmw.RoleOwner,
					map[string]any{"role": "manager", "reason": "runs tournaments"}), s.target.String()
			},
		},
		{
			name: "add allowed email", action: audit.ActionEmailAdded, targetType: "allowed_email",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				return postJSONAs(t, s.router, "/api/v1/admin/allowed-emails", s.owner, sharedmw.RoleOwner,
					map[string]any{"email": "new@test.com"}), "new@test.com"
			},
		},
		{
			name: "remove allowed email", action: audit.ActionEmailRemoved, targetType: "allowed_email",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				_, _ = s.st.AddAllowedEmail(context.Background(), store.AddAllowedEmailParams{Email: "old@test.com", Role: store.RolePlayer}, store.AuditEntry{})
				s.st.auditLogs = nil
				return deleteJSONAs(t, s.router, "/api/v1/admin/allowed-emails/old@test.com", s.owner, sharedmw.RoleOwner), "old@test.com"
			},
		},
		{
			name: "feedback status", action: audit.ActionFeedbackStatusChanged, targetType: "feedback",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				fb, _ := s.st.CreateFeedback(context.Background(), store.CreateFeedbackParams{PlayerID: s.target, Category: "bug", Description: "broken"})
				return putJSONAs(t, s.router, fmt.Sprintf("/api/v1/admin/feedback/%s/status", fb.ID), s.owner, sharedmw.RoleOwner,
					map[string]any{"status": "seen"}), fb.ID.String()
			},
		},
		{
			// The stub publisher cannot reach Redis, so the broadcast fails
			// with 503; the attempt is still audited.
			name: "broadcast", action: audit.ActionBroadcastSent, targetType: "broadcast",
			do: func(t *testing.T, s setup) (*httptest.ResponseRecorder, string) {
				return postJSONAs(t, s.router, "/api/v1/admin/broadcast", s.owner, sharedmw.RoleOwner,
					map[string]any{"message": "maintenance at noon"}), "all"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := newMockStore()
			s := setup{st: st, router: newTestRouter(st), owner: st.addPlayer(store.RoleOwner), target: st.addPlayer(store.RolePlayer)}
			rec, targetID := tc.do(t, s)
			if rec.Code >= 400 && tc.action != audit.ActionBroadcastSent {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
			if len(st.auditLogs) != 1 {
				t.Fatalf("expected 1 audit row, got %d: %+v", len(st.auditLogs), st.auditLogs)
			}
			got := st.auditLogs[0]
			if got.ActorID != s.owner || got.Action != tc.action || got.TargetType != tc.targetType || got.TargetID != targetID {
				t.Fatalf("unexpected row: %+v", got)
			}
			gotReason := ""
			if got.Reason != nil {
				gotReason = *got.Reason
			}
			if gotReason != tc.reason {
				t.Fatalf("reason = %q, want %q", gotReason, tc.reason)
			}
		})
	}
}

// Bans, unbans and role changes refuse to run without a reason, and nothing
// is written.
func TestAdminActions_RequireReason(t *testing.T) {
	for _, reason := range []any{nil, "", "   "} {
		t.Run(fmt.Sprintf("%q", reason), func(t *testing.T) {
			st := newMockStore()
			router := newTestRouter(st)
			owner := st.addPlayer(store.RoleOwner)
			target := st.addPlayer(store.RolePlayer)
			ban, _ := st.IssueBan(context.Background(), store.IssueBanParams{PlayerID: target, BannedBy: owner}, store.AuditEntry{})
			st.auditLogs = nil

			body := func(extra map[string]any) map[string]any {
				if reason != nil {
					extra["reason"] = reason
				}
				return extra
			}
			recs := map[string]*httptest.ResponseRecorder{
				"ban":   postJSONAs(t, router, fmt.Sprintf("/api/v1/admin/players/%s/ban", target), owner, sharedmw.RoleOwner, body(map[string]any{})),
				"unban": deleteBodyAs(t, router, fmt.Sprintf("/api/v1/admin/bans/%s", ban.ID), owner, sharedmw.RoleOwner, body(map[string]any{})),
				"role":  putJSONAs(t, router, fmt.Sprintf("/api/v1/admin/players/%s/role", target), owner, sharedmw.RoleOwner, body(map[string]any{"role": "manager"})),
			}
			for name, rec := range recs {
				if rec.Code != http.StatusBadRequest {
					t.Errorf("%s: expected 400, got %d: %s", name, rec.Code, rec.Body.String())
				}
			}
			if len(st.auditLogs) != 0 || len(st.bans) != 1 || st.bans[ban.ID].LiftedAt != nil {
				t.Fatalf("a refused action changed state: audit=%d bans=%d", len(st.auditLogs), len(st.bans))
			}
			if role, _ := st.GetPlayerRole(context.Background(), target); role != store.RolePlayer {
				t.Fatalf("role changed to %s", role)
			}
		})
	}
}

// The audit view narrows by actor, target and action, alone or together.
func TestListAuditLogs_FilterByActorTargetAction(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	alice := st.addPlayer(store.RoleManager)
	bob := st.addPlayer(store.RoleManager)
	p1, p2 := uuid.NewString(), uuid.NewString()
	for _, e := range []store.AuditEntry{
		{ActorID: alice, Action: audit.ActionBanIssued, TargetType: "player", TargetID: p1, Reason: "spam"},
		{ActorID: alice, Action: audit.ActionRoleChanged, TargetType: "player", TargetID: p2, Reason: "helper"},
		{ActorID: bob, Action: audit.ActionBanIssued, TargetType: "player", TargetID: p2, Reason: "abuse"},
	} {
		_ = st.LogAction(context.Background(), e)
	}

	list := func(q url.Values) []store.AuditLog {
		t.Helper()
		rec := getJSONAs(t, router, "/api/v1/admin/audit-logs?"+q.Encode(), alice, sharedmw.RoleManager)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d: %s", q.Encode(), rec.Code, rec.Body.String())
		}
		var logs []store.AuditLog
		if err := json.NewDecoder(rec.Body).Decode(&logs); err != nil {
			t.Fatal(err)
		}
		return logs
	}
	if got := list(url.Values{"actor": {alice.String()}}); len(got) != 2 {
		t.Errorf("actor: got %d rows, want 2", len(got))
	}
	if got := list(url.Values{"target": {p2}}); len(got) != 2 {
		t.Errorf("target: got %d rows, want 2", len(got))
	}
	if got := list(url.Values{"action": {audit.ActionBanIssued}, "target": {p2}}); len(got) != 1 || got[0].ActorID != bob || *got[0].Reason != "abuse" {
		t.Errorf("action+target: got %+v", got)
	}

	rec := getJSONAs(t, router, "/api/v1/admin/audit-logs?actor=not-a-uuid", alice, sharedmw.RoleManager)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad actor: expected 400, got %d", rec.Code)
	}
}
