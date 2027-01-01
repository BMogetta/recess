package api

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

// Every user-service response with a schema is validated against it, from
// the real handlers, empty and with rows.
func TestResponses_MatchSchemas(t *testing.T) {
	st := newMockStore()
	router, _, _ := newDeadLetterRouter(st)
	ctx := context.Background()
	player, target := uuid.New(), uuid.New()
	manager := st.addPlayer(store.RoleManager)
	playerRole, managerRole := sharedmw.RolePlayer, sharedmw.RoleManager
	path := func(format string, args ...any) string { return fmt.Sprintf(format, args...) }

	// Empty lists.
	testutil.CheckResponseSchema(t, "get_mutes.response", getJSONAs(t, router, path("/api/v1/players/%s/mutes", player), player, playerRole))
	testutil.CheckResponseSchema(t, "list_blocked_players.response", getJSONAs(t, router, path("/api/v1/players/%s/blocks", player), player, playerRole))
	testutil.CheckResponseSchema(t, "list_feedback.response", getJSONAs(t, router, "/api/v1/admin/feedback", manager, managerRole))
	testutil.CheckResponseSchema(t, "list_audit_logs.response", getJSONAs(t, router, "/api/v1/admin/audit-logs", manager, managerRole))

	// With rows.
	if err := st.MutePlayer(ctx, player, target); err != nil {
		t.Fatal(err)
	}
	postJSONAs(t, router, path("/api/v1/players/%s/block/%s", player, target), player, playerRole, nil)
	testutil.CheckResponseSchema(t, "create_feedback.response", postJSONAs(t, router, feedbackPath(player), player, playerRole,
		feedbackBody(map[string]any{"screenshot": screenshot("image/png", pngBytes)})))
	testutil.CheckResponseSchema(t, "create_feedback.response", postJSONAs(t, router, feedbackPath(player), player, playerRole, feedbackBody(nil)))
	_ = st.LogAction(ctx, store.AuditEntry{ActorID: manager, Action: audit.ActionBanIssued, TargetType: "player", TargetID: target.String(), Reason: "spam"})
	_ = st.LogAction(ctx, store.AuditEntry{ActorID: manager, Action: audit.ActionRoleChanged, TargetType: "player", TargetID: target.String()})

	testutil.CheckResponseSchema(t, "get_mutes.response", getJSONAs(t, router, path("/api/v1/players/%s/mutes", player), player, playerRole))
	testutil.CheckResponseSchema(t, "list_blocked_players.response", getJSONAs(t, router, path("/api/v1/players/%s/blocks", player), player, playerRole))
	testutil.CheckResponseSchema(t, "list_feedback.response", getJSONAs(t, router, "/api/v1/admin/feedback", manager, managerRole))
	testutil.CheckResponseSchema(t, "list_audit_logs.response", getJSONAs(t, router, "/api/v1/admin/audit-logs", manager, managerRole))
	// One owner answers, one is down.
	testutil.CheckResponseSchema(t, "list_dead_letters.response", getJSONAs(t, router, "/api/v1/admin/dead-letters", manager, managerRole))

	// Achievements, empty and with a row.
	if _, err := st.UpsertAchievement(ctx, player, "first_win", 1, 1); err != nil {
		t.Fatal(err)
	}
	testutil.CheckResponseSchema(t, "list_achievements.response", getJSONAs(t, router, path("/api/v1/players/%s/achievements", player), player, playerRole))
	testutil.CheckResponseSchema(t, "list_achievements.response", getJSONAs(t, router, path("/api/v1/players/%s/achievements", target), target, playerRole))
	testutil.CheckResponseSchema(t, "list_achievement_definitions.response", getJSONAs(t, router, "/api/v1/achievements/definitions", player, playerRole))
}
