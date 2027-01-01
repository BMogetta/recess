package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/events"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

// --- Broadcast ---------------------------------------------------------------

// newBroadcastRouter serves the router with a publisher on a working Redis,
// so a broadcast can actually be published.
func newBroadcastRouter(t *testing.T, st *mockStore) http.Handler {
	t.Helper()
	pub, _, _ := newTestPublisher(t)
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, pub, noopAuth, nil, nil)
}

func TestBroadcast(t *testing.T) {
	st := newMockStore()
	router := newBroadcastRouter(t, st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": "Server maintenance in 5 minutes",
		"type":    "warning",
	})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

// A broadcast reaches every connected player, so it must leave an audit row
// with who sent what.
func TestBroadcast_WritesAuditLog(t *testing.T) {
	st := newMockStore()
	router := newBroadcastRouter(t, st)
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": "<b>restart</b> soon", "type": "warning",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.auditLogs) != 1 {
		t.Fatalf("expected 1 audit row, got %d", len(st.auditLogs))
	}
	got := st.auditLogs[0]
	if got.ActorID != manager || got.Action != "broadcast_sent" || !strings.Contains(string(got.Details), "restart") {
		t.Fatalf("unexpected audit row: %+v details=%s", got, got.Details)
	}
	if !strings.Contains(string(got.Details), `"delivery":"delivered"`) {
		t.Fatalf("audit row must record delivery=delivered, got %s", got.Details)
	}
}

// A broadcast Redis refuses answers 503 with a generic message and is still
// audited, as failed.
func TestBroadcast_PublishFailure(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st) // stub publisher: Redis unreachable
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": "restart soon", "type": "info",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "localhost") || strings.Contains(rec.Body.String(), "dial") {
		t.Fatalf("503 body leaks internals: %s", rec.Body.String())
	}
	if len(st.auditLogs) != 1 || !strings.Contains(string(st.auditLogs[0].Details), `"delivery":"failed"`) {
		t.Fatalf("expected one audit row with delivery=failed, got %+v", st.auditLogs)
	}
}

func TestBroadcast_TooLong(t *testing.T) {
	st := newMockStore()
	router := newBroadcastRouter(t, st)
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": strings.Repeat("é", maxBroadcastLen+1),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": strings.Repeat("é", maxBroadcastLen),
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 at the limit, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBroadcast_DefaultType(t *testing.T) {
	st := newMockStore()
	router := newBroadcastRouter(t, st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": "Welcome everyone!",
	})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBroadcast_EmptyMessage(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": "",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBroadcast_InvalidType(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{
		"message": "hello",
		"type":    "error",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBroadcast_Unauthorized(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	rec := postJSONAs(t, router, "/api/v1/admin/broadcast", player, sharedmw.RolePlayer, map[string]any{
		"message": "hello",
	})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

// --- Allowed emails ----------------------------------------------------------

func TestListAllowedEmails(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	if _, err := st.AddAllowedEmail(context.Background(), store.AddAllowedEmailParams{
		Email: "a@test.com",
		Role:  store.RolePlayer,
	}, store.AuditEntry{}); err != nil {
		t.Fatal(err)
	}

	rec := getJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	resp := decodeResponse[[]store.AllowedEmail](t, rec)
	if len(resp) != 1 {
		t.Fatalf("expected 1 email, got %d", len(resp))
	}
}

func TestListAllowedEmails_Unauthorized(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	rec := getJSONAs(t, router, "/api/v1/admin/allowed-emails", player, sharedmw.RolePlayer)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAddAllowedEmail(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager, map[string]any{
		"email": "new@test.com",
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	emails, _ := st.ListAllowedEmails(context.Background())
	if len(emails) != 1 {
		t.Fatalf("expected 1 email, got %d", len(emails))
	}
}

func TestAddAllowedEmail_ManagerCannotInviteManager(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager, map[string]any{
		"email": "mgr@test.com",
		"role":  "manager",
	})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAddAllowedEmail_OwnerCanInviteManager(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	owner := st.addPlayer(store.RoleOwner)
	rec := postJSONAs(t, router, "/api/v1/admin/allowed-emails", owner, sharedmw.RoleOwner, map[string]any{
		"email": "mgr@test.com",
		"role":  "manager",
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAddAllowedEmail_EmptyEmail(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager, map[string]any{
		"email": "",
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRemoveAllowedEmail(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	if _, err := st.AddAllowedEmail(context.Background(), store.AddAllowedEmailParams{
		Email: "rm@test.com",
		Role:  store.RolePlayer,
	}, store.AuditEntry{}); err != nil {
		t.Fatal(err)
	}

	rec := deleteJSONAs(t, router, "/api/v1/admin/allowed-emails/rm@test.com", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	emails, _ := st.ListAllowedEmails(context.Background())
	if len(emails) != 0 {
		t.Fatalf("expected 0 emails, got %d", len(emails))
	}
}

// Invites are stored and removed trimmed and lowercased, whatever the admin
// typed, and the audit log names the stored form.
func TestAllowedEmails_NormalizeCaseAndSpaces(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager, map[string]any{
		"email": "  Alice@Example.COM ",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := st.allowedEmails["alice@example.com"]; !ok {
		t.Fatalf("stored emails = %v, want alice@example.com", st.allowedEmails)
	}

	rec = deleteJSONAs(t, router, "/api/v1/admin/allowed-emails/ALICE@example.com", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove: expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.allowedEmails) != 0 {
		t.Fatalf("entry not removed: %v", st.allowedEmails)
	}
	if len(st.auditLogs) != 2 {
		t.Fatalf("audit logs = %d, want 2", len(st.auditLogs))
	}
	for _, l := range st.auditLogs {
		if l.TargetID != "alice@example.com" {
			t.Errorf("audit target = %q, want alice@example.com", l.TargetID)
		}
	}
}

func TestAddAllowedEmail_BlankEmail(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)
	rec := postJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager, map[string]any{
		"email": "   ",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRemoveAllowedEmail_NotFound(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	manager := st.addPlayer(store.RoleManager)
	rec := deleteJSONAs(t, router, "/api/v1/admin/allowed-emails/nope@test.com", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// A manager must not remove or rewrite the invite of a manager or owner:
// GitHub login checks allowed_emails every time, so removing an owner's
// entry locks them out.
func TestAllowedEmails_ManagerCannotTouchHigherInvites(t *testing.T) {
	for _, role := range []store.PlayerRole{store.RoleManager, store.RoleOwner} {
		t.Run(string(role), func(t *testing.T) {
			st := newMockStore()
			router := newTestRouter(st)
			manager := st.addPlayer(store.RoleManager)
			email := "boss@test.com"
			if _, err := st.AddAllowedEmail(context.Background(), store.AddAllowedEmailParams{Email: email, Role: role}, store.AuditEntry{}); err != nil {
				t.Fatal(err)
			}

			rec := deleteJSONAs(t, router, "/api/v1/admin/allowed-emails/"+email, manager, sharedmw.RoleManager)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("remove: expected 403, got %d: %s", rec.Code, rec.Body.String())
			}
			rec = postJSONAs(t, router, "/api/v1/admin/allowed-emails", manager, sharedmw.RoleManager, map[string]any{
				"email": email, "role": "player",
			})
			if rec.Code != http.StatusForbidden {
				t.Fatalf("rewrite: expected 403, got %d: %s", rec.Code, rec.Body.String())
			}
			if got := st.allowedEmails[email].Role; got != role {
				t.Fatalf("entry role changed to %s", got)
			}
		})
	}
}

func TestAllowedEmails_OwnerCanRemoveManagerInvite(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	owner := st.addPlayer(store.RoleOwner)
	if _, err := st.AddAllowedEmail(context.Background(), store.AddAllowedEmailParams{Email: "m@test.com", Role: store.RoleManager}, store.AuditEntry{}); err != nil {
		t.Fatal(err)
	}
	rec := deleteJSONAs(t, router, "/api/v1/admin/allowed-emails/m@test.com", owner, sharedmw.RoleOwner)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

// --- List players ------------------------------------------------------------

func TestListPlayers(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	st.players = []store.Player{
		{ID: uuid.New(), Username: "alice", Role: store.RolePlayer},
		{ID: uuid.New(), Username: "bob", Role: store.RoleManager},
	}

	manager := st.addPlayer(store.RoleManager)
	rec := getJSONAs(t, router, "/api/v1/admin/players", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	resp := decodeResponse[[]store.Player](t, rec)
	if len(resp) != 3 { // alice, bob and the calling manager
		t.Fatalf("expected 3 players, got %d", len(resp))
	}
}

func TestListPlayers_Unauthorized(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	rec := getJSONAs(t, router, "/api/v1/admin/players", player, sharedmw.RolePlayer)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

// --- Set player role ---------------------------------------------------------

func TestSetPlayerRole(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	target := uuid.New()
	st.players = []store.Player{
		{ID: target, Username: "alice", Role: store.RolePlayer},
	}

	owner := st.addPlayer(store.RoleOwner)
	path := fmt.Sprintf("/api/v1/admin/players/%s/role", target)
	rec := putJSONAs(t, router, path, owner, sharedmw.RoleOwner, map[string]any{
		"role": "manager", "reason": "promotion",
	})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	for _, p := range st.players {
		if p.ID == target && p.Role != store.RoleManager {
			t.Fatalf("expected role=manager, got %s", p.Role)
		}
	}
}

// A role change revokes the target's families: they go on the session
// denylist (so tokens with the old role stop working everywhere at once) and
// each gets a player.session.revoked so ws-gateway closes its sockets.
func TestSetPlayerRole_RevokesTargetSessions(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ctx := context.Background()
	sub := rdb.Subscribe(ctx, channelSessionRevoked)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}

	st := newMockStore()
	router := NewRouter(st, NewPublisher(rdb, nil), func(next http.Handler) http.Handler { return next }, nil, nil)
	target := uuid.New()
	st.players = []store.Player{{ID: target, Username: "alice", Role: store.RoleManager}}
	fam1, fam2 := uuid.New(), uuid.New()
	st.sessions[target] = []uuid.UUID{fam1, fam2}
	owner := st.addPlayer(store.RoleOwner)

	rec := putJSONAs(t, router, fmt.Sprintf("/api/v1/admin/players/%s/role", target), owner, sharedmw.RoleOwner,
		map[string]any{"role": "player", "reason": "demotion"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	dl := sharedmw.NewRedisDenylist(rdb)
	for _, sid := range []uuid.UUID{fam1, fam2} {
		if ok, err := dl.IsRevoked(ctx, sid.String()); err != nil || !ok {
			t.Errorf("family %s not denylisted (ok=%v err=%v)", sid, ok, err)
		}
	}
	seen := map[string]bool{}
	for range 2 {
		select {
		case msg := <-sub.Channel():
			var evt events.PlayerSessionRevoked
			if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
				t.Fatal(err)
			}
			if evt.PlayerID != target.String() || evt.Reason != "role_changed" {
				t.Errorf("event = %+v", evt)
			}
			seen[evt.SessionID] = true
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for player.session.revoked")
		}
	}
	if !seen[fam1.String()] || !seen[fam2.String()] {
		t.Errorf("published session ids = %v", seen)
	}
}

// Removing an invite denylists the families the store revoked and publishes
// player.session.revoked for each, so the player's open sockets close.
func TestRemoveAllowedEmail_AnnouncesRevokedSessions(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ctx := context.Background()
	sub := rdb.Subscribe(ctx, channelSessionRevoked)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}

	st := newMockStore()
	router := NewRouter(st, NewPublisher(rdb, nil), func(next http.Handler) http.Handler { return next }, nil, nil)
	manager := st.addPlayer(store.RoleManager)
	if _, err := st.AddAllowedEmail(ctx, store.AddAllowedEmailParams{Email: "gone@test.com", Role: store.RolePlayer}, store.AuditEntry{}); err != nil {
		t.Fatal(err)
	}
	target, fam := uuid.New(), uuid.New()
	st.inviteSessions = map[string][]store.RevokedSessions{
		"gone@test.com": {{PlayerID: target, SessionIDs: []uuid.UUID{fam}}},
	}

	rec := deleteJSONAs(t, router, "/api/v1/admin/allowed-emails/gone@test.com", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	if ok, err := sharedmw.NewRedisDenylist(rdb).IsRevoked(ctx, fam.String()); err != nil || !ok {
		t.Errorf("family not denylisted (ok=%v err=%v)", ok, err)
	}
	select {
	case msg := <-sub.Channel():
		var evt events.PlayerSessionRevoked
		if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
			t.Fatal(err)
		}
		if evt.PlayerID != target.String() || evt.SessionID != fam.String() || evt.Reason != "invite_removed" {
			t.Errorf("event = %+v", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for player.session.revoked")
	}
}

func TestSetPlayerRole_ManagerForbidden(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	target := uuid.New()
	st.players = []store.Player{
		{ID: target, Username: "alice", Role: store.RolePlayer},
	}

	manager := st.addPlayer(store.RoleManager)
	path := fmt.Sprintf("/api/v1/admin/players/%s/role", target)
	rec := putJSONAs(t, router, path, manager, sharedmw.RoleManager, map[string]any{
		"role": "manager", "reason": "promotion",
	})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSetPlayerRole_CannotDemoteSelf(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	owner := st.addPlayer(store.RoleOwner)
	st.players = []store.Player{
		{ID: owner, Username: "admin", Role: store.RoleOwner},
	}

	path := fmt.Sprintf("/api/v1/admin/players/%s/role", owner)
	rec := putJSONAs(t, router, path, owner, sharedmw.RoleOwner, map[string]any{
		"role": "player", "reason": "promotion",
	})

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSetPlayerRole_MissingRole(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	target := uuid.New()
	st.players = []store.Player{
		{ID: target, Username: "alice", Role: store.RolePlayer},
	}

	owner := st.addPlayer(store.RoleOwner)
	path := fmt.Sprintf("/api/v1/admin/players/%s/role", target)
	rec := putJSONAs(t, router, path, owner, sharedmw.RoleOwner, map[string]any{})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

// Role-change failures must map to generic responses: the handler used to
// return the raw store error text with a 500.
func TestSetPlayerRole_GenericErrors(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	owner := st.addPlayer(store.RoleOwner)
	otherOwner := st.addPlayer(store.RoleOwner)
	bot := st.addPlayer(store.RolePlayer)
	st.markBot(bot)

	cases := []struct {
		name   string
		target uuid.UUID
		role   string
		want   int
		body   string
	}{
		{"missing player", uuid.New(), "manager", http.StatusNotFound, "player not found"},
		{"demote another owner", otherOwner, "player", http.StatusForbidden, "forbidden"},
		{"promote a bot", bot, "manager", http.StatusForbidden, "forbidden"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := fmt.Sprintf("/api/v1/admin/players/%s/role", c.target)
			rec := putJSONAs(t, router, path, owner, sharedmw.RoleOwner, map[string]any{"role": c.role, "reason": "test"})
			if rec.Code != c.want {
				t.Fatalf("expected %d, got %d: %s", c.want, rec.Code, rec.Body.String())
			}
			if got := decodeResponse[map[string]string](t, rec)["error"]; got != c.body {
				t.Fatalf("expected error %q, got %q", c.body, got)
			}
		})
	}
}

// The audit view can be narrowed to the service where the action happened.
func TestListAuditLogs_FilterByService(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)

	_ = st.LogAction(context.Background(), store.AuditEntry{ActorID: manager, Action: "ban_issued", TargetType: "player", TargetID: uuid.NewString()})
	_, _ = st.RecordRemoteAudit(context.Background(), store.RemoteAuditEntry{
		EventID: uuid.New(), Service: "chat-service", ActorID: manager,
		Action: "message_hidden", TargetType: "room_message", TargetID: uuid.NewString(),
	})

	rec := getJSONAs(t, router, "/api/v1/admin/audit-logs?service=chat-service", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var logs []store.AuditLog
	if err := json.NewDecoder(rec.Body).Decode(&logs); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Service != "chat-service" || logs[0].Action != "message_hidden" {
		t.Fatalf("unexpected rows: %+v", logs)
	}
}

// Each admin has a per-action budget: past it, the action answers 429 and
// nothing happens.
func TestAdminRateLimits(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_BAN_PER_HOUR", "2")
	t.Setenv("ADMIN_RATE_LIMIT_BROADCAST_PER_HOUR", "1")
	st := newMockStore()
	pub, rdb, _ := newTestPublisher(t)
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, pub, noopAuth, nil, sharedmw.NewActorLimiter(rdb, "user-service"))
	manager := st.addPlayer(store.RoleManager)

	for i := range 3 {
		target := st.addPlayer(store.RolePlayer)
		rec := postJSONAs(t, router, "/api/v1/admin/players/"+target.String()+"/ban", manager, sharedmw.RoleManager, map[string]any{"reason": "spam"})
		want := http.StatusCreated
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("ban %d: got %d, want %d: %s", i+1, rec.Code, want, rec.Body.String())
		}
	}
	if n := len(st.bans); n != 2 {
		t.Fatalf("expected 2 bans, the third was rate limited; got %d", n)
	}

	// Another admin has their own budget; another action has its own too.
	other := st.addPlayer(store.RoleManager)
	target := st.addPlayer(store.RolePlayer)
	if rec := postJSONAs(t, router, "/api/v1/admin/players/"+target.String()+"/ban", other, sharedmw.RoleManager, map[string]any{"reason": "spam"}); rec.Code != http.StatusCreated {
		t.Fatalf("other admin: got %d, want 201", rec.Code)
	}
	if rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{"message": "hi"}); rec.Code != http.StatusNoContent {
		t.Fatalf("first broadcast: got %d, want 204", rec.Code)
	}
	if rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, map[string]any{"message": "hi"}); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second broadcast: got %d, want 429", rec.Code)
	}
}

// Only a failure before any write gives the admin's token back: a ban whose
// target role cannot be loaded is refunded, a failed ban insert is not.
func TestAdminRateLimits_RefundOnlyBeforeSideEffects(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_BAN_PER_HOUR", "1")
	st := newMockStore()
	pub, rdb, _ := newTestPublisher(t)
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, pub, noopAuth, nil, sharedmw.NewActorLimiter(rdb, "user-service"))
	manager := st.addPlayer(store.RoleManager)
	target := st.addPlayer(store.RolePlayer)
	ban := func() int {
		return postJSONAs(t, router, "/api/v1/admin/players/"+target.String()+"/ban", manager, sharedmw.RoleManager, map[string]any{"reason": "spam"}).Code
	}

	st.roleErr = errors.New("db down")
	for i := range 3 {
		if code := ban(); code != http.StatusInternalServerError {
			t.Fatalf("pre-check failure %d: got %d, want 500 (never 429)", i+1, code)
		}
	}
	st.roleErr = nil
	st.issueBanErr = errors.New("connection reset during commit")
	if code := ban(); code != http.StatusInternalServerError {
		t.Fatalf("insert failure: got %d, want 500", code)
	}
	st.issueBanErr = nil
	if code := ban(); code != http.StatusTooManyRequests {
		t.Fatalf("after a failed write the token is spent: got %d, want 429", code)
	}
}

// A broadcast whose publish fails is audited before the 503, so it spends
// the budget: retrying cannot write unlimited audit rows.
func TestAdminRateLimits_FailedBroadcastConsumes(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_BROADCAST_PER_HOUR", "1")
	st := newMockStore()
	_, rdb, _ := newTestPublisher(t) // limiter Redis works; the publisher's does not
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, stubPublisher(), noopAuth, nil, sharedmw.NewActorLimiter(rdb, "user-service"))
	manager := st.addPlayer(store.RoleManager)
	body := map[string]any{"message": "restart soon", "type": "info"}

	if rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, body); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("first broadcast: got %d, want 503", rec.Code)
	}
	if rec := postJSONAs(t, router, "/api/v1/admin/broadcast", manager, sharedmw.RoleManager, body); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("retry: got %d, want 429", rec.Code)
	}
	if len(st.auditLogs) != 1 {
		t.Fatalf("audit rows: %d, want 1", len(st.auditLogs))
	}
}
