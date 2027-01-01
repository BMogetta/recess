package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	sharedmw "github.com/recess/shared/middleware"
)

// limiter rate-limits admin actions per actor and player writes per player;
// nil disables it (tests).
func NewRouter(st store.Store, pub *Publisher, authMW func(http.Handler) http.Handler, schemas *sharedmw.SchemaRegistry, limiter *sharedmw.ActorLimiter, opts ...RouterOption) http.Handler {
	var o routerOptions
	for _, opt := range opts {
		opt(&o)
	}
	r := chi.NewRouter()
	r.Use(sharedmw.Recoverer)
	r.Use(sharedmw.Tracing("user-service", func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.RequestLog(func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(bodyLimit)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	r.Get("/metrics", promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{},
	).ServeHTTP)

	// validate wraps schema validation; no-op when schemas is nil (tests).
	validate := func(name string) func(http.Handler) http.Handler {
		if schemas == nil {
			return func(next http.Handler) http.Handler { return next }
		}
		return schemas.ValidateBody(name)
	}

	// rl applies the per-admin budget of an action (sharedmw.AdminRateLimit).
	// It runs after requireRole so a refused non-admin spends nothing.
	rl := func(action string) func(http.Handler) http.Handler {
		return limiter.Middleware(sharedmw.AdminRateLimit(action))
	}
	// prl applies a player's write budget (sharedmw.PlayerRateLimit), keyed
	// by the authenticated caller.
	prl := func(action string) func(http.Handler) http.Handler {
		return limiter.Middleware(sharedmw.PlayerRateLimit(action))
	}

	// Idempotency-Key on the friend request, stored in the publisher's Redis;
	// nil without one (tests), which passes requests through.
	idem := sharedmw.NewIdempotency(pub.redisClient(), "user-service").Middleware

	// Public, outside the auth group: the achievement catalog is the same for
	// every client and holds no player data (see handleListAchievementDefinitions).
	r.Get("/api/v1/achievements/definitions", handleListAchievementDefinitions())

	r.Group(func(r chi.Router) {
		r.Use(authMW)

		// --- Profiles ------------------------------------------------------------
		r.Get("/api/v1/players/{playerID}/profile", handleGetProfile(st))
		r.With(prl(sharedmw.PlayerActionProfile), validate("upsert_profile.request")).Put("/api/v1/players/{playerID}/profile", handleUpsertProfile(st))
		r.With(prl(sharedmw.PlayerActionProfile), validate("update_avatar.request")).Put("/api/v1/players/{playerID}/profile/avatar", handleUpdateAvatar(st))

		// --- Player search -------------------------------------------------------
		r.Get("/api/v1/players/search", handleSearchPlayer(st))

		// --- Friendships ---------------------------------------------------------
		r.Get("/api/v1/players/{playerID}/friends", handleListFriends(st))
		r.Get("/api/v1/players/{playerID}/friends/pending", handleListPendingRequests(st))
		r.With(prl(sharedmw.PlayerActionFriendRequest), idem).Post("/api/v1/players/{playerID}/friends/{targetID}", handleSendFriendRequest(st, pub))
		r.With(prl(sharedmw.PlayerActionFriendship)).Put("/api/v1/players/{playerID}/friends/{requesterID}/accept", handleAcceptFriendRequest(st, pub))
		r.With(prl(sharedmw.PlayerActionFriendship)).Delete("/api/v1/players/{playerID}/friends/{requesterID}/decline", handleDeclineFriendRequest(st))
		r.With(prl(sharedmw.PlayerActionFriendship)).Delete("/api/v1/players/{playerID}/friends/{friendID}", handleRemoveFriend(st))

		// --- Blocks --------------------------------------------------------------
		r.With(prl(sharedmw.PlayerActionBlock)).Post("/api/v1/players/{playerID}/block/{targetID}", handleBlockPlayer(st))
		r.With(prl(sharedmw.PlayerActionBlock)).Delete("/api/v1/players/{playerID}/block/{targetID}", handleUnblockPlayer(st))
		r.Get("/api/v1/players/{playerID}/blocks", handleListBlockedPlayers(st))

		// --- Mutes ---------------------------------------------------------------
		r.With(prl(sharedmw.PlayerActionMute), validate("mute_player.request")).Post("/api/v1/players/{playerID}/mute", handleMutePlayer(st))
		r.With(prl(sharedmw.PlayerActionMute)).Delete("/api/v1/players/{playerID}/mute/{mutedID}", handleUnmutePlayer(st))
		r.Get("/api/v1/players/{playerID}/mutes", handleGetMutes(st))

		// --- Achievements --------------------------------------------------------
		r.Get("/api/v1/players/{playerID}/achievements", handleListAchievements(st))

		// --- Player settings -----------------------------------------------------
		r.Get("/api/v1/players/{playerID}/settings", handleGetPlayerSettings(st))
		r.With(prl(sharedmw.PlayerActionSettings), validate("upsert_player_settings.request")).Put("/api/v1/players/{playerID}/settings", handleUpsertPlayerSettings(st))

		// --- Admin: bans ---------------------------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(requireRole(st, sharedmw.RoleManager))
			r.With(validate("issue_ban.request"), rl(sharedmw.AdminActionBan), sharedmw.Audited(audit.ActionBanIssued)).Post("/api/v1/admin/players/{playerID}/ban", handleIssueBan(st, pub))
			r.With(validate("lift_ban.request"), rl(sharedmw.AdminActionUnban), sharedmw.Audited(audit.ActionBanLifted)).Delete("/api/v1/admin/bans/{banID}", handleLiftBan(st, pub))
			r.Get("/api/v1/admin/players/{playerID}/bans", handleListBans(st))
		})

		// --- Admin: reports ------------------------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(requireRole(st, sharedmw.RoleManager))
			r.Get("/api/v1/admin/reports", handleListPendingReports(st))
			r.Get("/api/v1/admin/players/{playerID}/reports", handleListReportsByPlayer(st))
			r.With(validate("review_report.request"), rl(sharedmw.AdminActionReportReview), sharedmw.Audited(audit.ActionReportReviewed)).Put("/api/v1/admin/reports/{reportID}/review", handleReviewReport(st))
		})

		// --- Admin: feedback -----------------------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(requireRole(st, sharedmw.RoleManager))
			r.Get("/api/v1/admin/feedback", handleListFeedback(st))
			r.Get("/api/v1/admin/feedback/{feedbackID}/screenshot", handleGetFeedbackScreenshot(st))
			r.With(validate("update_feedback_status.request"), rl(sharedmw.AdminActionFeedbackReview), sharedmw.Audited(audit.ActionFeedbackStatusChanged)).Put("/api/v1/admin/feedback/{feedbackID}/status", handleSetFeedbackStatus(st))
		})

		// --- Admin: broadcast ----------------------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(requireRole(st, sharedmw.RoleManager))
			r.With(validate("admin_broadcast.request"), rl(sharedmw.AdminActionBroadcast), sharedmw.Audited(audit.ActionBroadcastSent)).Post("/api/v1/admin/broadcast", handleBroadcast(st, pub))
		})

		// --- Admin: players & allowed emails -------------------------------------
		r.Group(func(r chi.Router) {
			r.Use(requireRole(st, sharedmw.RoleManager))
			r.Get("/api/v1/admin/allowed-emails", handleListAllowedEmails(st))
			r.With(validate("add_allowed_email.request"), rl(sharedmw.AdminActionAllowedEmail), sharedmw.Audited(audit.ActionEmailAdded)).Post("/api/v1/admin/allowed-emails", handleAddAllowedEmail(st))
			r.With(rl(sharedmw.AdminActionAllowedEmail), sharedmw.Audited(audit.ActionEmailRemoved)).Delete("/api/v1/admin/allowed-emails/{email}", handleRemoveAllowedEmail(st, pub))
			r.Get("/api/v1/admin/players", handleListPlayers(st))
			r.With(requireRole(st, sharedmw.RoleOwner), validate("set_player_role.request"), rl(sharedmw.AdminActionRoleChange), sharedmw.Audited(audit.ActionRoleChanged)).Put("/api/v1/admin/players/{playerID}/role", handleSetPlayerRole(st, pub))
			r.Get("/api/v1/admin/audit-logs", handleListAuditLogs(st))
		})

		// --- Admin: dead letters -------------------------------------------------
		// Failed Streams events and archived Asynq tasks of every owning service
		// (DeadLetterOwner); replays and discards are audited.
		r.Group(func(r chi.Router) {
			r.Use(requireRole(st, sharedmw.RoleManager))
			r.Get("/api/v1/admin/dead-letters", handleListDeadLetters(o.deadLetterOwners))
			r.With(validate("dead_letter_action.request"), rl(sharedmw.AdminActionDeadLetter), sharedmw.Audited(audit.ActionDeadLetterReplayed)).Post("/api/v1/admin/dead-letters/replay", handleDeadLetterAction(st, o.deadLetterOwners, true))
			r.With(validate("dead_letter_action.request"), rl(sharedmw.AdminActionDeadLetter), sharedmw.Audited(audit.ActionDeadLetterDiscarded)).Post("/api/v1/admin/dead-letters/discard", handleDeadLetterAction(st, o.deadLetterOwners, false))
		})

		// --- Player: reports -----------------------------------------------------
		r.With(prl(sharedmw.PlayerActionReport), validate("create_report.request")).Post("/api/v1/players/{playerID}/report", handleCreateReport(st))

		// --- Player: feedback ----------------------------------------------------
		// The rate limit runs before validation so malformed bodies spend the
		// budget too.
		r.With(feedbackLimit(limiter), validate("create_feedback.request")).Post("/api/v1/players/{playerID}/feedback", handleCreateFeedback(st))
	}) // end auth group

	return r
}

// IsAdminRoute reports whether r targets an admin route (/api/v1/admin/...):
// bans, report reviews, broadcasts, roles and allowed emails. Managers and
// owners may use them during maintenance mode; requireRole still re-reads the
// caller's role from the database.
func IsAdminRoute(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/api/v1/admin/")
}

// --- helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// defaultBodyLimit caps request bodies on every route but feedback creation
// (see bodyLimit).
const defaultBodyLimit = 64 << 10

// maxReasonLen caps free-text moderation fields (ban reason, report reason,
// report resolution). It matches the maxLength in their JSON Schemas and is
// checked in handlers too so the limit holds without the schema middleware.
const maxReasonLen = 500

func tooLong(s string) bool {
	return utf8.RuneCountInString(s) > maxReasonLen
}

// requireReason checks the reason an admin action must give: present,
// not blank and at most maxReasonLen. It writes the 400 and returns false
// otherwise; the reason comes back trimmed.
func requireReason(w http.ResponseWriter, reason *string) (string, bool) {
	if reason == nil || strings.TrimSpace(*reason) == "" {
		writeError(w, http.StatusBadRequest, "reason is required")
		return "", false
	}
	trimmed := strings.TrimSpace(*reason)
	if tooLong(trimmed) {
		writeError(w, http.StatusBadRequest, "reason is too long")
		return "", false
	}
	return trimmed, true
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// requireRole gates the admin routes. The JWT role is only a first filter:
// a token keeps its role for up to its 15-minute lifetime, so a demoted or
// deleted manager would keep admin access until it expires. The caller's
// current role is re-read from players on every admin request and handlers
// see that role through callerRole.
func requireRole(st store.Store, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return &roleGate{next: next, check: func(w http.ResponseWriter, r *http.Request) {
			tokenRole, ok := sharedmw.RoleFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if !hasRole(tokenRole, role) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			current, err := st.GetPlayerRole(r.Context(), callerID)
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			if err != nil {
				slog.ErrorContext(r.Context(), "admin: load caller role", "player_id", callerID, "error", err)
				writeError(w, http.StatusInternalServerError, "internal error")
				return
			}
			if !hasRole(string(current), role) {
				slog.WarnContext(r.Context(), "admin: token role is stale", "player_id", callerID, "token_role", tokenRole, "current_role", current)
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			ctx := context.WithValue(r.Context(), currentRoleKey{}, string(current))
			next.ServeHTTP(w, r.WithContext(ctx))
		}}
	}
}

// roleGate is the handler requireRole wraps around a route. It is a named
// type so route tests can tell admin routes apart by their chain.
type roleGate struct {
	next  http.Handler
	check http.HandlerFunc
}

func (g *roleGate) ServeHTTP(w http.ResponseWriter, r *http.Request) { g.check(w, r) }

type currentRoleKey struct{}

// callerRole returns the caller's role as re-read by requireRole, falling
// back to the JWT role on routes that requireRole does not guard.
func callerRole(ctx context.Context) string {
	if role, ok := ctx.Value(currentRoleKey{}).(string); ok {
		return role
	}
	role, _ := sharedmw.RoleFromContext(ctx)
	return role
}

// hasRole returns true if the caller's role meets or exceeds the required role.
// Role hierarchy: player < manager < owner.
func hasRole(role, required string) bool {
	rank := map[string]int{
		sharedmw.RolePlayer:  1,
		sharedmw.RoleManager: 2,
		sharedmw.RoleOwner:   3,
	}
	return rank[role] >= rank[required]
}
