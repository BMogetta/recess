package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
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
		logAudit(r.Context(), st, callerID, "broadcast_sent", "broadcast", "all", map[string]any{
			"message":  req.Message,
			"type":     req.Type,
			"delivery": delivery,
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
	Email string          `json:"email"`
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
		})
		if errors.Is(err, store.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to add email")
			return
		}
		logAudit(r.Context(), st, callerID, "email_added", "allowed_email", req.Email, map[string]any{
			"role": string(req.Role),
		})
		writeJSON(w, http.StatusCreated, entry)
	}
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
func handleRemoveAllowedEmail(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := chi.URLParam(r, "email")
		if email == "" {
			writeError(w, http.StatusBadRequest, "email is required")
			return
		}
		err := st.RemoveAllowedEmail(r.Context(), email, manageableRole(callerRole(r.Context())))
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
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		logAudit(r.Context(), st, callerID, "email_removed", "allowed_email", email, nil)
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
	Role store.PlayerRole `json:"role"`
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

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if callerID == playerID {
			if callerRole(r.Context()) == sharedmw.RoleOwner && string(req.Role) != sharedmw.RoleOwner {
				writeError(w, http.StatusForbidden, "cannot demote yourself")
				return
			}
		}

		revoked, err := st.SetPlayerRole(r.Context(), playerID, req.Role)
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
		if len(revoked) > 0 {
			pub.PublishSessionsRevoked(r.Context(), playerID, revoked, "role_changed")
		}
		logAudit(r.Context(), st, callerID, "role_changed", "player", playerID.String(), map[string]any{
			"new_role": string(req.Role),
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
