package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	sharedmw "github.com/recess/shared/middleware"
)

type broadcastRequest struct {
	Message string `json:"message"`
	Type    string `json:"type"` // "info" | "warning"
}

// maxBroadcastLen matches admin_broadcast.request.json; checked here too so
// the limit holds where the schema middleware is not wired.
const maxBroadcastLen = 500

// POST /api/v1/admin/broadcast
func handleBroadcast(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req broadcastRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if req.Message == "" {
			writeError(w, http.StatusBadRequest, "message is required")
			return
		}
		if utf8.RuneCountInString(req.Message) > maxBroadcastLen {
			writeError(w, http.StatusBadRequest, "message is too long")
			return
		}
		if req.Type == "" {
			req.Type = "info"
		}
		if req.Type != "info" && req.Type != "warning" {
			writeError(w, http.StatusBadRequest, "type must be info or warning")
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		pubErr := pub.PublishBroadcast(r.Context(), req.Message, req.Type, callerID.String())
		delivery := "delivered"
		if pubErr != nil {
			delivery = "failed"
			slog.ErrorContext(r.Context(), "admin: publish broadcast", "actor_id", callerID, "error", pubErr)
		}
		// The attempt is audited either way: a failed broadcast is still an
		// admin action someone may need to explain.
		logAudit(r.Context(), st, store.AuditEntry{
			ActorID:    callerID,
			Action:     audit.ActionBroadcastSent,
			TargetType: "broadcast",
			TargetID:   "all",
			Details: map[string]any{
				"message":  req.Message,
				"type":     req.Type,
				"delivery": delivery,
			},
		})
		if pubErr != nil {
			// Not refundable: the attempt is audited and the publish may
			// have gone out (a lost reply), so it spends the admin's budget.
			writeError(w, http.StatusServiceUnavailable, "broadcast unavailable")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /api/v1/admin/allowed-emails
func handleListAllowedEmails(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entries, err := st.ListAllowedEmails(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list allowed emails")
			return
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

type addAllowedEmailRequest struct {
	Email string           `json:"email"`
	Role  store.PlayerRole `json:"role"`
}

// POST /api/v1/admin/allowed-emails
func handleAddAllowedEmail(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req addAllowedEmailRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		req.Email = normalizeEmail(req.Email)
		if req.Email == "" {
			writeError(w, http.StatusBadRequest, "email is required")
			return
		}
		if req.Role == "" {
			req.Role = store.RolePlayer
		}

		maxRole := manageableRole(callerRole(r.Context()))
		if !hasRole(string(maxRole), string(req.Role)) {
			writeError(w, http.StatusForbidden, "managers can only invite players")
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		entry, err := st.AddAllowedEmail(r.Context(), store.AddAllowedEmailParams{
			Email:     req.Email,
			Role:      req.Role,
			InvitedBy: &callerID,
			MaxRole:   maxRole,
		}, store.AuditEntry{
			ActorID:    callerID,
			Action:     audit.ActionEmailAdded,
			TargetType: "allowed_email",
			TargetID:   req.Email,
			Details:    map[string]any{"role": string(req.Role)},
		})
		if errors.Is(err, store.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to add email")
			return
		}
		sharedmw.MarkAuditRecorded(r.Context())
		writeJSON(w, http.StatusCreated, entry)
	}
}

// normalizeEmail is the form allow-list entries are stored and matched in
// (the store applies the same lower(btrim()) in SQL), so the audit log names
// the entry that was actually written or removed.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// manageableRole is the highest allowed-email role a caller may create,
// rewrite or remove: managers handle player invites only, owners any.
func manageableRole(role string) store.PlayerRole {
	if role == sharedmw.RoleOwner {
		return store.RoleOwner
	}
	return store.RolePlayer
}

// DELETE /api/v1/admin/allowed-emails/{email}
//
// Removing an invite locks its holder out: the store revokes the families of
// the players signed in with that email, and they are announced here so
// their access tokens stop working and their sockets close at once.
func handleRemoveAllowedEmail(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := normalizeEmail(chi.URLParam(r, "email"))
		if email == "" {
			writeError(w, http.StatusBadRequest, "email is required")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		revoked, err := st.RemoveAllowedEmail(r.Context(), email, manageableRole(callerRole(r.Context())), store.AuditEntry{
			ActorID:    callerID,
			Action:     audit.ActionEmailRemoved,
			TargetType: "allowed_email",
			TargetID:   email,
		})
		if errors.Is(err, store.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "email not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to remove email")
			return
		}
		sharedmw.MarkAuditRecorded(r.Context())
		for _, rs := range revoked {
			pub.PublishSessionsRevoked(r.Context(), rs.PlayerID, rs.SessionIDs, "invite_removed")
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /api/v1/admin/players
func handleListPlayers(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		offset := 0
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		if v := r.URL.Query().Get("offset"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				offset = n
			}
		}
		players, err := st.ListPlayers(r.Context(), limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list players")
			return
		}
		writeJSON(w, http.StatusOK, players)
	}
}

type setRoleRequest struct {
	Role   store.PlayerRole `json:"role"`
	Reason *string          `json:"reason"`
}

// PUT /api/v1/admin/players/{playerID}/role
//
// A role change revokes the target's refresh token families: their access
// tokens carry the old role, and the services that trust the JWT role would
// otherwise honor it until the tokens expire. The player signs in again.
func handleSetPlayerRole(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player_id")
			return
		}
		var req setRoleRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if req.Role == "" {
			writeError(w, http.StatusBadRequest, "role is required")
			return
		}
		reason, ok := requireReason(w, req.Reason)
		if !ok {
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if callerID == playerID {
			if callerRole(r.Context()) == sharedmw.RoleOwner && string(req.Role) != sharedmw.RoleOwner {
				writeError(w, http.StatusForbidden, "cannot demote yourself")
				return
			}
		}

		revoked, err := st.SetPlayerRole(r.Context(), playerID, req.Role, store.AuditEntry{
			ActorID:    callerID,
			Action:     audit.ActionRoleChanged,
			TargetType: "player",
			TargetID:   playerID.String(),
			Reason:     reason,
			Details:    map[string]any{"new_role": string(req.Role)},
		})
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "player not found")
			return
		}
		if errors.Is(err, store.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "admin: set player role", "player_id", playerID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to set role")
			return
		}
		sharedmw.MarkAuditRecorded(r.Context())
		if len(revoked) > 0 {
			pub.PublishSessionsRevoked(r.Context(), playerID, revoked, "role_changed")
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
