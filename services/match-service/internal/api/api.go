package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/match-service/internal/queue"
	"github.com/recess/shared/config"
	apierrors "github.com/recess/shared/errors"
	"github.com/recess/shared/featureflags"
	sharedmw "github.com/recess/shared/middleware"
)

// FlagRankedEnabled gates new enqueue requests into the ranked queue.
// Default ON so missing flag / Unleash outage keeps ranked working.
// Flag OFF = kill switch; already-proposed matches can still be accepted
// or declined, only the entry point is blocked.
const FlagRankedEnabled = "ranked-matchmaking-enabled"

// NewRouter builds the match-service HTTP router.
// schemas may be nil — request validation is skipped (tests only).
// flags may be nil — gating falls back to "flag OFF" (never block).
// limiter applies each player's queue write budget; nil disables it (tests).
func NewRouter(svc *queue.Service, authMW func(http.Handler) http.Handler, schemas *sharedmw.SchemaRegistry, flags featureflags.Checker, limiter *sharedmw.ActorLimiter) http.Handler {
	r := chi.NewRouter()

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	validate := func(name string) func(http.Handler) http.Handler {
		if schemas == nil {
			return func(next http.Handler) http.Handler { return next }
		}
		return schemas.ValidateBody(name)
	}

	queueLimit := limiter.Middleware(sharedmw.PlayerRateLimit(sharedmw.PlayerActionQueue))
	responseLimit := limiter.Middleware(sharedmw.PlayerRateLimit(sharedmw.PlayerActionMatchResponse))

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authMW)

		r.With(queueLimit).Post("/queue", handleJoinQueue(svc, flags))
		r.Get("/queue/cooldown", handleGetCooldown(svc))
		r.Get("/queue/status", handleGetStatus(svc))
		r.With(queueLimit).Delete("/queue", handleLeaveQueue(svc))
		r.With(responseLimit, validate("accept_match.request")).Post("/queue/accept", handleAcceptMatch(svc))
		r.With(responseLimit, validate("decline_match.request")).Post("/queue/decline", handleDeclineMatch(svc))
		r.Delete("/queue/players/{id}/state", handleResetPlayer(svc))
	})

	return r
}

// POST /api/v1/queue
// Adds the authenticated player to the ranked matchmaking queue.
// 503 if the ranked-matchmaking-enabled feature flag is OFF (ops kill switch).
// 429 if the player is serving a queue ban (repeated declines or timeouts,
// reason "declines") or a no-show cooldown (reason "no_show"), with
// retry_after_secs and Retry-After.
// 403 if the player was banned platform-wide (player.banned).
// 409 if the player is already in the queue, confirming a proposed match, or
// in a ranked session.
// 503 if rating-service cannot provide the player's MMR.
func handleJoinQueue(svc *queue.Service, flags featureflags.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if flags != nil && !flags.IsEnabled(FlagRankedEnabled, true) {
			writeError(w, http.StatusServiceUnavailable, "ranked_disabled")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
			return
		}

		pos, err := svc.Enqueue(r.Context(), playerID)
		if err != nil {
			var banned *queue.ErrBanned
			if errors.As(err, &banned) {
				writeCooldown(w, "queue ban active", queue.CooldownReasonDeclines, banned.RetryAfterSecs)
				return
			}
			var cooldown *queue.ErrNoShowCooldown
			if errors.As(err, &cooldown) {
				writeCooldown(w, "queue cooldown active", queue.CooldownReasonNoShow, cooldown.RetryAfterSecs)
				return
			}
			if errors.Is(err, queue.ErrAlreadyQueued) {
				writeError(w, http.StatusConflict, "already in queue")
				return
			}
			if errors.Is(err, queue.ErrMatchPending) {
				writeError(w, http.StatusConflict, "match pending confirmation")
				return
			}
			if errors.Is(err, queue.ErrInSession) {
				writeError(w, http.StatusConflict, "already in a ranked game")
				return
			}
			if errors.Is(err, queue.ErrPlatformBanned) {
				writeError(w, http.StatusForbidden, "banned")
				return
			}
			if errors.Is(err, queue.ErrRatingUnavailable) {
				writeError(w, http.StatusServiceUnavailable, "rating unavailable")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to join queue")
			return
		}

		writeJSON(w, http.StatusOK, pos)
	}
}

// GET /api/v1/queue/cooldown
// How long the authenticated player must wait before queueing again: the
// longer of a no-show cooldown and a decline ban. retry_after_secs is 0 when
// they may queue now.
func handleGetCooldown(svc *queue.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
			return
		}
		info, err := svc.CooldownStatus(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get cooldown")
			return
		}
		writeJSON(w, http.StatusOK, info)
	}
}

// GET /api/v1/queue/status
// The authenticated player's own queue state: idle, queued (with joined_at)
// or match_found (with match_id, accepted and expires_in_secs). Clients read
// it on load and after a reconnect to recover a match_found they missed.
func handleGetStatus(svc *queue.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
			return
		}
		info, err := svc.Status(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get queue status")
			return
		}
		writeJSON(w, http.StatusOK, info)
	}
}

// DELETE /api/v1/queue
// Removes the authenticated player from the ranked matchmaking queue.
// 204 whether or not the player was actually queued (idempotent).
func handleLeaveQueue(svc *queue.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
			return
		}

		if _, err := svc.Dequeue(r.Context(), playerID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to leave queue")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /api/v1/queue/accept
// Body: { "match_id": "uuid" }
// Records that the player accepts the proposed match.
// 404 if the match has expired or already been resolved.
// 503 if the match could not be started; both players are back in the queue.
func handleAcceptMatch(svc *queue.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MatchID string `json:"match_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
			return
		}

		matchID, err := uuid.Parse(req.MatchID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid match_id")
			return
		}

		if err := svc.Accept(r.Context(), playerID, matchID); err != nil {
			if errors.Is(err, queue.ErrMatchNotFound) {
				writeError(w, http.StatusNotFound, "match not found or already expired")
				return
			}
			if errors.Is(err, queue.ErrNotMatchParticipant) {
				writeError(w, http.StatusForbidden, "not a participant in this match")
				return
			}
			if errors.Is(err, queue.ErrMatchStartFailed) {
				writeError(w, http.StatusServiceUnavailable, "match could not be started, returned to queue")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to accept match")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /api/v1/queue/decline
// Body: { "match_id": "uuid" }
// Records that the player declines the proposed match.
// 404 if the match has expired or already been resolved.
func handleDeclineMatch(svc *queue.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MatchID string `json:"match_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, apierrors.Unauthorized)
			return
		}

		matchID, err := uuid.Parse(req.MatchID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid match_id")
			return
		}

		if err := svc.Decline(r.Context(), playerID, matchID); err != nil {
			if errors.Is(err, queue.ErrMatchNotFound) {
				writeError(w, http.StatusNotFound, "match not found or already expired")
				return
			}
			if errors.Is(err, queue.ErrNotMatchParticipant) {
				writeError(w, http.StatusForbidden, "not a participant in this match")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to decline match")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// DELETE /api/v1/queue/players/{id}/state
// Resets all queue state for a player: queue entry, bans, decline history.
// Only available when TEST_MODE=true. Returns 404 in production.
func handleResetPlayer(svc *queue.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if config.Env("TEST_MODE", "false") != "true" {
			http.NotFound(w, r)
			return
		}

		playerID, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}

		if err := svc.ResetPlayer(r.Context(), playerID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to reset player state")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeCooldown(w http.ResponseWriter, msg, reason string, retryAfterSecs int) {
	w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfterSecs))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		"error":            msg,
		"reason":           reason,
		"retry_after_secs": retryAfterSecs,
	})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
