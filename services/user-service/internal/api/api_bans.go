package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

func handleIssueBan(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		var req struct {
			Reason    *string `json:"reason"`
			ExpiresAt *string `json:"expires_at"` // RFC3339; omit for permanent
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		var expiresAt *time.Time
		if req.ExpiresAt != nil {
			t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid expires_at format, expected RFC3339")
				return
			}
			if !t.After(time.Now()) {
				// A ban that is already over would still publish
				// player.banned and sign the player out everywhere.
				writeError(w, http.StatusBadRequest, "expires_at must be in the future")
				return
			}
			expiresAt = &t
		}
		if req.Reason != nil && tooLong(*req.Reason) {
			writeError(w, http.StatusBadRequest, "reason is too long")
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if !authorizeBanTarget(w, r, st, callerID, playerID) {
			return
		}
		ban, err := st.IssueBan(r.Context(), store.IssueBanParams{
			PlayerID:  playerID,
			BannedBy:  callerID,
			Reason:    req.Reason,
			ExpiresAt: expiresAt,
		})
		if err != nil {
			if errors.Is(err, store.ErrForbidden) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to issue ban")
			return
		}
		pub.PublishPlayerBanned(r.Context(), ban)
		logAudit(r.Context(), st, callerID, "ban_issued", "player", playerID.String(), map[string]any{
			"ban_id":     ban.ID.String(),
			"reason":     req.Reason,
			"expires_at": ban.ExpiresAt,
		})
		writeJSON(w, http.StatusCreated, ban)
	}
}

func handleLiftBan(st store.Store, pub *Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		banID, err := uuid.Parse(chi.URLParam(r, "banID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid ban id")
			return
		}

		ban, err := st.GetBan(r.Context(), banID)
		if err != nil {
			writeError(w, http.StatusNotFound, "ban not found")
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if !authorizeBanTarget(w, r, st, callerID, ban.PlayerID) {
			return
		}
		if err := st.LiftBan(r.Context(), banID, callerID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "ban not found or already lifted")
				return
			}
			if errors.Is(err, store.ErrForbidden) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to lift ban")
			return
		}
		pub.PublishPlayerUnbanned(r.Context(), banID, ban.PlayerID, callerID)
		logAudit(r.Context(), st, callerID, "ban_lifted", "ban", banID.String(), map[string]any{
			"player_id": ban.PlayerID.String(),
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

// authorizeBanTarget enforces the moderation hierarchy for issuing or lifting
// a ban: the caller's role must be strictly higher than the target's, owners
// can never be banned, and nobody can act on themselves. It writes the error
// response and returns false when the action is not allowed. The store query
// enforces the same rule against the caller's current DB role.
func authorizeBanTarget(w http.ResponseWriter, r *http.Request, st store.Store, callerID, targetID uuid.UUID) bool {
	if callerID == targetID {
		writeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	targetRole, err := st.GetPlayerRole(r.Context(), targetID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "player not found")
		return false
	}
	if err != nil {
		// Nothing was written yet: the admin's rate-limit token comes back.
		sharedmw.MarkRefundable(r)
		writeError(w, http.StatusInternalServerError, "failed to load player")
		return false
	}
	if targetRole == store.RoleOwner || hasRole(string(targetRole), callerRole(r.Context())) {
		writeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}

func handleListBans(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		bans, err := st.ListBans(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list bans")
			return
		}
		// A nil slice encodes as null; the admin bans tab calls .filter()
		// on the result and crashed on a player with no bans.
		if bans == nil {
			bans = []store.Ban{}
		}
		writeJSON(w, http.StatusOK, bans)
	}
}
