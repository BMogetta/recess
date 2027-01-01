package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/shared/audit"
	"github.com/recess/shared/featureflags"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/redis/go-redis/v9"
)

// MaxMoveBodyBytes bounds a move request body. The payload is stored and
// served back as sent, and the largest real move of any game is a few
// hundred bytes, so 16 KiB leaves ample room. A larger body gets 400.
const MaxMoveBodyBytes = 16 << 10

// NewRouter builds and returns the main HTTP router.
// verifier may be nil: auth middleware is skipped (tests only).
// rdb may be nil: the per-player rate limits are skipped (tests only).
// schemas may be nil: the embedded schemas are compiled here. Request
// validation is never skipped, so TEST_MODE and tests exercise it too.
func NewRouter(
	lobbyService *lobby.Service,
	rt *runtime.Service,
	st store.Store,
	hub *ws.Hub,
	verifier *sharedmw.TokenVerifier,
	eventStore *events.Store,
	schemas *sharedmw.SchemaRegistry,
	rdb *redis.Client,
	flags featureflags.Checker,
) http.Handler {
	r := chi.NewRouter()

	r.Use(sharedmw.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(sharedmw.Tracing("game-server", func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(sharedmw.RequestLog(func(req *http.Request) string {
		return chi.RouteContext(req.Context()).RoutePattern()
	}))
	r.Use(metricsMiddleware)
	r.Use(sharedmw.MaxBodySize(1 << 20)) // 1 MB

	r.Get("/healthz", handleHealth)
	r.Get("/metrics", promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{},
	).ServeHTTP)

	// authMW is nil in test mode — all protected routes are open.
	var authMW func(http.Handler) http.Handler
	if verifier != nil {
		authMW = sharedmw.Require(verifier, sharedmw.NewRedisDenylist(rdb))
	} else {
		authMW = func(next http.Handler) http.Handler { return next }
	}

	if schemas == nil {
		var err error
		schemas, err = sharedmw.NewSchemaRegistry()
		if err != nil {
			// The schemas are embedded at build time, so this is a build defect.
			panic("api: compile embedded JSON schemas: " + err.Error())
		}
	}
	validate := schemas.ValidateBody

	// Per-admin budget for force-closes and per-player write budgets; no
	// limiter without Redis (tests).
	var actorLimiter *sharedmw.ActorLimiter
	if rdb != nil {
		actorLimiter = sharedmw.NewActorLimiter(rdb, "game-server")
	}
	forceCloseLimit := actorLimiter.Middleware(sharedmw.AdminRateLimit(sharedmw.AdminActionForceClose))
	prl := func(action string) func(http.Handler) http.Handler {
		return actorLimiter.Middleware(sharedmw.PlayerRateLimit(action))
	}
	roomCreateLimit := prl(sharedmw.PlayerActionRoomCreate)
	roomLimit := prl(sharedmw.PlayerActionRoom)
	roomSettingsLimit := prl(sharedmw.PlayerActionRoomSettings)
	sessionLimit := prl(sharedmw.PlayerActionSession)
	moveLimit := prl(sharedmw.PlayerActionMove)
	reactionLimit := prl(sharedmw.PlayerActionReaction)

	// Idempotency-Key on the writes a client retries after a timeout; nil
	// without Redis (tests), which passes requests through. It runs last in
	// each chain, after rate limiting and validation.
	idem := sharedmw.NewIdempotency(rdb, "game-server").Middleware

	// API routes: protected in production, open when verifier is nil (tests).
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authMW)

		r.Get("/games", handleListGames(flags))
		r.Get("/bots/profiles", handleListBotProfiles())

		r.Get("/players/{playerID}/sessions", handleListPlayerSessions(st))
		r.Get("/players/{playerID}/stats", handleGetPlayerStats(st))
		r.Get("/players/{playerID}/stats/games", handleListPlayerGameStats(st))
		r.Get("/players/{playerID}/matches", handleListPlayerMatches(st))
		r.Get("/players/{playerID}/friend-games", handleListFriendGames(lobbyService))
		r.With(roomCreateLimit, validate("create_room.request"), idem).Post("/rooms", handleCreateRoom(lobbyService, st, flags))
		r.Get("/rooms", handleListRooms(lobbyService))
		r.Get("/rooms/{roomID}", handleGetRoom(lobbyService))
		r.With(roomLimit, validate("join_room.request"), idem).Post("/rooms/join", handleJoinRoom(lobbyService, hub, st))
		r.With(roomLimit, validate("leave_room.request")).Post("/rooms/{roomID}/leave", handleLeaveRoom(lobbyService, rt, hub))
		r.With(roomLimit, validate("start_game.request")).Post("/rooms/{roomID}/start", handleStartGame(lobbyService, rt, hub))
		r.With(roomSettingsLimit, validate("update_room_setting.request")).Put("/rooms/{roomID}/settings/{key}", handleUpdateRoomSetting(lobbyService, hub))
		r.With(roomLimit, validate("add_bot.request")).Post("/rooms/{roomID}/bots", handleAddBot(rt, hub, st))
		r.With(roomLimit, validate("remove_bot.request")).Delete("/rooms/{roomID}/bots/{botID}", handleRemoveBot(rt, hub, st))

		r.Get("/sessions/{sessionID}", handleGetSession(rt, lobbyService))
		r.With(sessionLimit).Post("/sessions/{sessionID}/ready", handlePlayerReady(rt, hub, st))
		r.Get("/sessions/{sessionID}/events", handleGetSessionEvents(eventStore, st, rt, lobbyService))
		r.With(sessionLimit, validate("surrender.request")).Post("/sessions/{sessionID}/surrender", handleSurrender(rt, hub, st))
		r.With(sessionLimit, validate("vote_rematch.request")).Post("/sessions/{sessionID}/rematch", handleRematch(lobbyService, rt, hub))
		r.With(sessionLimit, validate("vote_pause.request")).Post("/sessions/{sessionID}/pause", handleVotePause(rt, hub))
		r.With(sessionLimit, validate("vote_resume.request")).Post("/sessions/{sessionID}/resume", handleVoteResume(rt, hub))
		r.With(reactionLimit, validate("send_reaction.request")).Post("/sessions/{sessionID}/reactions", handleSendReaction(rt, hub))
		r.With(requireRole(sharedmw.RoleManager)).Get("/admin/stats", handleGetSystemStats(st, rdb))
		r.With(requireRole(sharedmw.RoleManager), validate("force_close_session.request"), forceCloseLimit, sharedmw.Audited(audit.ActionSessionForceClosed)).Delete("/sessions/{sessionID}", handleForceCloseSession(rt, hub))
		r.Get("/sessions/{sessionID}/history", handleGetSessionHistory(st, rt, lobbyService))
		r.With(moveLimit, sharedmw.MaxBodySize(MaxMoveBodyBytes), validate("apply_move.request"), idem).Post("/sessions/{sessionID}/move", handleMove(rt, hub, st))

		// Debug-only routes (TEST_MODE or ALLOW_DEBUG_SCENARIOS=true).
		// Used to load specific game states for QA without playing through
		// to them organically.
		if debugScenariosEnabled() {
			r.Get("/games/{gameID}/scenarios", handleListScenarios)
			r.With(validate("load_state.request")).Post("/sessions/{sessionID}/debug/load-state", handleLoadState(rt, hub, st))
			r.With(validate("load_scenario.request")).Post("/sessions/{sessionID}/debug/load-scenario", handleLoadScenario(rt, hub, st))
		}
	})

	return r
}

// IsModerationRoute reports whether r is an admin or moderation request that
// managers and owners may still make during maintenance mode: anything under
// /api/v1/admin/ and a session force-close (DELETE /api/v1/sessions/{id}).
// Gameplay stays blocked for everyone.
func IsModerationRoute(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") {
		return true
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/v1/sessions/")
	return ok && r.Method == http.MethodDelete && rest != "" && !strings.Contains(rest, "/")
}

// --- Health ------------------------------------------------------------------

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// roleRank orders the roles: player < manager < owner.
var roleRank = map[string]int{
	sharedmw.RolePlayer:  0,
	sharedmw.RoleManager: 1,
	sharedmw.RoleOwner:   2,
}

// hasMinimumRole reports whether the caller's role is at least minimum.
// A missing role never passes.
func hasMinimumRole(r *http.Request, minimum string) bool {
	role, ok := sharedmw.RoleFromContext(r.Context())
	if !ok {
		return false
	}
	return roleRank[role] >= roleRank[minimum]
}

// requireRole returns a middleware that allows access only to players whose
// role is >= the required role in the hierarchy: player < manager < owner.
func requireRole(minimum string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return roleGate(func(w http.ResponseWriter, r *http.Request) {
			_, ok := sharedmw.PlayerIDFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if !hasMinimumRole(r, minimum) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// roleGate is the handler requireRole wraps around a route. It is a named
// type so route tests can tell admin routes apart by their chain.
type roleGate func(http.ResponseWriter, *http.Request)

func (g roleGate) ServeHTTP(w http.ResponseWriter, r *http.Request) { g(w, r) }

// --- Helpers -----------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// gameAlreadyStartedMsg is the 409 body of a start that lost to another
// start of the same room.
const gameAlreadyStartedMsg = "game already started"

func writeLobbyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, lobby.ErrRoomNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, lobby.ErrGameNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, lobby.ErrRoomFull):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, lobby.ErrAlreadyInRoom):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, lobby.ErrPlayerBusy):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, lobby.ErrGameAlreadyStarted):
		// Before ErrRoomNotWaiting, which it wraps: the client gets the
		// short "game already started" message.
		writeError(w, http.StatusConflict, gameAlreadyStartedMsg)
	case errors.Is(err, lobby.ErrRoomNotWaiting):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, lobby.ErrRankedRoom):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, lobby.ErrNotOwner):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, lobby.ErrNotEnoughPlayer):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, lobby.ErrSoloNotSupported):
		writeError(w, http.StatusBadRequest, lobby.ErrSoloNotSupported.Error())
	case errors.Is(err, lobby.ErrUnknownSetting):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, lobby.ErrInvalidSettingVal):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, runtime.ErrNotParticipant):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, runtime.ErrNotFinished):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeRuntimeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, runtime.ErrSessionNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, runtime.ErrGameNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, runtime.ErrGameOver):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrSuspended):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrMoveConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrAlreadyCommitted):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrNotParticipant):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, runtime.ErrRematchNotAllowedRanked):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, runtime.ErrNotFinished):
		// The session is still finishing: the same request succeeds shortly.
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrRematchClosed):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrNotYourTurn):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, runtime.ErrInvalidMove):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func mustParseUUID(w http.ResponseWriter, r *http.Request, param string) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, param))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid "+param)
		return uuid.Nil
	}
	return id
}
