package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	error_message "github.com/recess/shared/errors"
	"github.com/recess/shared/logsafe"
	sharedmw "github.com/recess/shared/middleware"
)

// GET /api/v1/players/{playerID}/sessions
// Only the player themselves or a manager or owner may list a player's
// active sessions; anyone else gets 403. The response is GameSessionDTO, which
// carries no game state.
func handleListPlayerSessions(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player_id")
			return
		}
		callerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}
		if callerID != playerID && !hasMinimumRole(r, sharedmw.RoleManager) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		sessions, err := st.ListActiveSessions(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list sessions")
			return
		}
		out := make([]GameSessionDTO, 0, len(sessions))
		for _, s := range sessions {
			out = append(out, sessionToDTO(s))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// GET /api/v1/players/{playerID}/stats
// No ownership check — player stats are visible to all authenticated users
// (opponents can view each other's history).
func handleGetPlayerStats(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player_id")
			return
		}
		stats, err := st.GetPlayerStats(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get stats")
			return
		}
		writeJSON(w, http.StatusOK, stats)
	}
}

// GET /api/v1/players/{playerID}/stats/games
// No ownership check: per game stats are public like the totals above and
// the profile they appear on (any authenticated user may view any profile).
func handleListPlayerGameStats(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player_id")
			return
		}
		games, err := st.ListPlayerGameStats(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get stats")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"player_id": playerID,
			"games":     games,
		})
	}
}

// GET /api/v1/players/{playerID}/matches?limit=20&offset=0
// No ownership check — player matches are visible to all authenticated users
// (opponents can view each other's history).
func handleListPlayerMatches(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player_id")
			return
		}

		limit := 20
		offset := 0
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 100 {
				limit = n
			}
		}
		if v := r.URL.Query().Get("offset"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				offset = n
			}
		}

		matches, err := st.ListPlayerMatches(r.Context(), playerID, limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list matches")
			return
		}

		total, err := st.CountPlayerMatches(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to count matches")
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"matches": matches,
			"total":   total,
		})
	}
}

// --- Sessions ----------------------------------------------------------------

type moveRequest struct {
	Payload map[string]any `json:"payload"`
	// Phase is the simultaneous phase id the move was made for, when the
	// client names one: the move is refused with 409 unless that phase is
	// still open. Without it a commit goes to whatever phase is open.
	Phase *int `json:"phase,omitempty"`
}

// POST /api/v1/sessions/{sessionID}/move
func handleMove(rt *runtime.Service, hub *ws.Hub, st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		var req moveRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}

		var result runtime.MoveResult
		if req.Phase != nil {
			result, err = rt.ApplyPhaseMove(r.Context(), sessionID, playerID, req.Payload, *req.Phase)
		} else {
			result, err = rt.ApplyMove(r.Context(), sessionID, playerID, req.Payload)
		}
		if err != nil {
			writeRuntimeError(w, err)
			return
		}
		eventType := ws.EventMoveApplied
		if result.IsOver {
			eventType = ws.EventGameOver
		}
		players, _ := st.ListRoomPlayers(r.Context(), result.Session.RoomID)
		rt.BroadcastMove(r.Context(), hub, result, eventType, players)
		movesTotal.WithLabelValues(result.Session.GameID).Inc()
		if !result.IsOver {
			// If the next player (or a player of a simultaneous phase) is
			// a bot, fire its move asynchronously. A no-op for humans.
			rt.FireBots(r.Context(), hub, result)
		}
		writeJSON(w, http.StatusOK, MoveAckResponse{
			MoveNumber: result.Session.MoveCount,
			IsOver:     result.IsOver,
			Committed:  result.CommittedBy != nil,
		})
	}
}

// authorizeSessionRead applies the spectator rules to the session read
// routes (GET /sessions/{id}, /events, /history), so following a live game
// over HTTP is allowed exactly where watching it over the WebSocket is:
// seated players always, anyone else only where lobby.SessionAccessFor
// admits them. A finished session stays open to every signed-in caller, as
// replays are public. Lookup errors fail closed. It writes the error
// response and returns false when the caller may not read the session.
func authorizeSessionRead(w http.ResponseWriter, r *http.Request, lobbySvc *lobby.Service, session store.GameSession, callerID uuid.UUID) bool {
	if session.FinishedAt != nil {
		return true
	}
	access, err := lobbySvc.SessionAccessFor(r.Context(), session, callerID)
	if err != nil {
		slog.ErrorContext(r.Context(), "session read: access check", "session_id", session.ID, "error", err)
		if errors.Is(err, lobby.ErrFriendsUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "service unavailable")
		} else {
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return false
	}
	if !access.MayRead() {
		writeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}

// GET /api/v1/sessions/{sessionID}
//
// Seated players and allowed spectators only while the session runs; see
// authorizeSessionRead.
func handleGetSession(rt *runtime.Service, lobbySvc *lobby.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		session, state, result, err := rt.GetSessionAndState(r.Context(), sessionID)
		if err != nil {
			writeRuntimeError(w, err)
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if !authorizeSessionRead(w, r, lobbySvc, session, callerID) {
			return
		}
		filteredState := rt.FilterState(session.GameID, state, callerID)
		if session.FinishedAt != nil {
			filteredState = rt.RedactFinishedState(session.GameID, filteredState)
		}
		// Who still owes a move in a simultaneous phase, plus the caller's
		// own committed move so a reconnecting player sees their choice.
		phase, err := rt.PhaseFor(r.Context(), session, state, callerID)
		if err != nil {
			slog.ErrorContext(r.Context(), "get session: phase status", "session_id", sessionID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		writeJSON(w, http.StatusOK, SessionResponse{
			Session: sessionToDTO(session),
			State:   filteredState,
			Result:  result,
			Phase:   phase,
		})
	}
}

// GET /api/v1/sessions/{sessionID}/events
//
// Same access as /history (authorizeSessionRead); move payloads of an active
// session are filtered per caller with the same rule, and those of a
// finished session go through the game's FinishedRedactor.
func handleGetSessionEvents(ev *events.Store, st store.Store, rt *runtime.Service, lobbySvc *lobby.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		session, err := st.GetGameSession(r.Context(), sessionID)
		if err != nil {
			writeError(w, http.StatusNotFound, "session not found")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if !authorizeSessionRead(w, r, lobbySvc, session, callerID) {
			return
		}
		evts, err := ev.Read(r.Context(), sessionID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get events")
			return
		}
		dtos := make([]SessionEventDTO, len(evts))
		for i, e := range evts {
			dtos[i] = sessionEventToDTO(e)
			switch {
			case session.FinishedAt == nil && e.PlayerID != nil:
				mover := *e.PlayerID
				dtos[i].Payload = mapEventMovePayload(dtos[i].Payload, func(p map[string]any) map[string]any {
					return rt.FilterMovePayload(session.GameID, p, mover, callerID)
				})
			case session.FinishedAt != nil:
				dtos[i].Payload = mapEventMovePayload(dtos[i].Payload, func(p map[string]any) map[string]any {
					return rt.RedactFinishedMovePayload(session.GameID, p)
				})
			}
		}
		writeJSON(w, http.StatusOK, dtos)
	}
}

// POST /api/v1/sessions/{sessionID}/ready
func handlePlayerReady(rt *runtime.Service, hub *ws.Hub, st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID := mustParseUUID(w, r, "sessionID")
		if sessionID == uuid.Nil {
			return
		}
		playerID, _ := sharedmw.PlayerIDFromContext(r.Context())

		result, err := rt.VoteReady(r.Context(), sessionID, playerID)
		if err != nil {
			writeRuntimeError(w, err)
			return
		}

		if result.AllReady {
			session, err := st.GetGameSession(r.Context(), sessionID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal error")
				return
			}
			// Cancel ready timer — all players confirmed in time.
			// Start turn timer now that the game is truly underway.
			rt.OnAllReady(r.Context(), session, hub)
		} else {
			// Broadcast partial progress so clients can show "waiting" UI.
			session, _ := st.GetGameSession(r.Context(), sessionID)
			hub.Broadcast(r.Context(), session.RoomID, ws.Event{
				Type:    ws.EventPlayerReady,
				Payload: result,
			})
		}

		writeJSON(w, http.StatusOK, result)
	}
}

type surrenderRequest struct{}

// POST /api/v1/sessions/{sessionID}/surrender
func handleSurrender(rt *runtime.Service, hub *ws.Hub, st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		var req surrenderRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}

		result, err := rt.Surrender(r.Context(), sessionID, playerID)
		if err != nil {
			writeRuntimeError(w, err)
			return
		}
		players, _ := st.ListRoomPlayers(r.Context(), result.Session.RoomID)
		if result.IsOver {
			rt.BroadcastMove(r.Context(), hub, result, ws.EventGameOver, players)
		} else {
			// The player left a game of three or more and the others play
			// on: the turn may have passed to a bot.
			rt.BroadcastMove(r.Context(), hub, result, ws.EventMoveApplied, players)
			// Before the ready check completes no bot may move; the last
			// ready vote fires it through OnAllReady.
			if !result.BeforeStart {
				rt.FireBots(r.Context(), hub, result)
			}
		}
		writeJSON(w, http.StatusOK, MoveAckResponse{
			MoveNumber: result.Session.MoveCount,
			IsOver:     result.IsOver,
		})
	}
}

type rematchRequest struct{}

// POST /api/v1/sessions/{sessionID}/rematch
func handleRematch(lobbySvc *lobby.Service, rt *runtime.Service, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		var req rematchRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}

		vote, err := rt.CastRematchVote(r.Context(), sessionID, playerID)
		if err != nil {
			writeRuntimeError(w, err)
			return
		}
		votes, totalPlayers, roomID, rematchReady, sessionMode := vote.Votes, vote.TotalPlayers, vote.RoomID, vote.Claimed, vote.Mode
		if vote.NewOwnerID != nil {
			// The claim freed the seat of an owner who withdrew: clients in
			// the room (and in it again if the start falls back to it) learn
			// the new owner as on a leave.
			hub.Broadcast(r.Context(), roomID, ws.Event{
				Type:    ws.EventOwnerChanged,
				Payload: map[string]any{"owner_id": vote.NewOwnerID},
			})
		}
		if rematchReady {
			// This request won the rematch claim, so it starts the next
			// session for the room whoever cast the last vote: StartRematch
			// has no owner check. It keeps the original mode and refuses
			// ranked, which VoteRematch already rejects upstream.
			newSession, err := lobbySvc.StartRematch(r.Context(), roomID, sessionMode)
			if errors.Is(err, lobby.ErrGameAlreadyStarted) {
				// The owner pressed Start while the room was waiting for this
				// rematch, and that start won: the players already got its
				// session_started, so no rematch_ready sends them back.
				slog.InfoContext(r.Context(), "rematch: game already started", "room_id", roomID)
				writeError(w, http.StatusConflict, gameAlreadyStartedMsg)
				return
			}
			if err != nil {
				slog.ErrorContext(r.Context(), "rematch: auto-start failed", "room_id", roomID, "error", err)
				// Fall back to sending players to the room.
				hub.Broadcast(r.Context(), roomID, ws.Event{
					Type:    ws.EventRematchReady,
					Payload: map[string]any{"room_id": roomID},
				})
			} else {
				rt.StartSession(r.Context(), newSession, hub, runtime.DefaultReadyTimeout)
				rt.BroadcastSessionStarted(r.Context(), hub, newSession)
				// A bot that moves first is fired by OnAllReady, as for the
				// first game: firing here would move during the ready phase.

				slog.InfoContext(r.Context(), "rematch: new session started", "room_id", roomID, "session_id", newSession.ID)
			}
		} else {
			hub.Broadcast(r.Context(), roomID, ws.Event{
				Type: ws.EventRematchVote,
				Payload: map[string]any{
					"player_id":     playerID.String(),
					"votes":         len(votes),
					"total_players": totalPlayers,
				},
			})
		}
		writeJSON(w, http.StatusOK, RematchResponse{
			Votes:        len(votes),
			TotalPlayers: totalPlayers,
		})
	}
}

// GET /api/v1/sessions/{sessionID}/history
//
// A finished session is readable by any authenticated user: replays are
// public. An active session only by its seated players and the callers who
// may spectate it (authorizeSessionRead). While the session is active, each
// move's state_after goes through the game's StateFilter and each payload
// through its MovePayloadFilter for the caller, so hidden information (other
// players' hands, cards kept or returned) does not leak mid-game. Finished
// sessions return everything so replays can show it, except the deal secret
// and what the game's FinishedRedactor keeps secret for good.
func handleGetSessionHistory(st store.Store, rt *runtime.Service, lobbySvc *lobby.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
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
		session, err := st.GetGameSession(r.Context(), sessionID)
		if err != nil {
			writeError(w, http.StatusNotFound, "session not found")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if !authorizeSessionRead(w, r, lobbySvc, session, callerID) {
			return
		}
		moves, err := st.ListSessionMoves(r.Context(), sessionID, limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to get history")
			return
		}
		dtos := make([]MoveDTO, len(moves))
		for i, m := range moves {
			dtos[i] = moveToDTO(m)
			switch {
			case session.FinishedAt == nil:
				dtos[i].StateAfter = stateAfterView(m.StateAfter, func(s engine.GameState) engine.GameState {
					return rt.FilterState(session.GameID, s, callerID)
				})
				if p, ok := dtos[i].Payload.(map[string]any); ok {
					dtos[i].Payload = rt.FilterMovePayload(session.GameID, p, m.PlayerID, callerID)
				}
			case session.FinishedAt != nil:
				dtos[i].StateAfter = stateAfterView(m.StateAfter, func(s engine.GameState) engine.GameState {
					return rt.RedactFinishedState(session.GameID, s)
				})
				if p, ok := dtos[i].Payload.(map[string]any); ok {
					dtos[i].Payload = rt.RedactFinishedMovePayload(session.GameID, p)
				}
			}
		}
		writeJSON(w, http.StatusOK, dtos)
	}
}

// mapEventMovePayload returns payload with view applied to the nested move
// payload of a move event. Events without one pass through unchanged.
func mapEventMovePayload(payload any, view func(map[string]any) map[string]any) any {
	outer, ok := payload.(map[string]any)
	if !ok {
		return payload
	}
	move, ok := outer["payload"].(map[string]any)
	if !ok {
		return payload
	}
	out := make(map[string]any, len(outer))
	for k, v := range outer {
		out[k] = v
	}
	out["payload"] = view(move)
	return out
}

// stateAfterView returns the base64 state_after passed through view (a
// caller's StateFilter, or the finished-session redaction). It fails closed:
// a state that cannot be decoded or re-encoded is dropped rather than
// returned as stored.
func stateAfterView(raw []byte, view func(engine.GameState) engine.GameState) string {
	if len(raw) == 0 {
		return ""
	}
	var state engine.GameState
	if err := json.Unmarshal(raw, &state); err != nil {
		return ""
	}
	out, err := json.Marshal(view(state))
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(out)
}

// --- Pause / Resume ----------------------------------------------------------

// POST /api/v1/sessions/{sessionID}/pause
func handleVotePause(rt *runtime.Service, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}

		result, err := rt.VotePause(r.Context(), sessionID, playerID)
		if err != nil {
			switch {
			case errors.Is(err, runtime.ErrSessionNotFound):
				writeError(w, http.StatusNotFound, err.Error())
			case errors.Is(err, runtime.ErrGameOver):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, runtime.ErrAlreadyPaused):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, runtime.ErrSoloPause):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, runtime.ErrNotParticipant):
				writeError(w, http.StatusForbidden, err.Error())
			default:
				writeError(w, http.StatusInternalServerError, "internal error")
			}
			return
		}

		session, _, _, err := rt.GetSessionAndState(r.Context(), sessionID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}

		if result.AllVoted {
			// Use the DB-assigned suspended_at so the broadcast timestamp
			// matches persisted state exactly — otherwise replay / audit
			// tooling would see a fresh wall-clock reading per handler call.
			hub.Broadcast(r.Context(), session.RoomID, ws.Event{
				Type:    ws.EventSessionSuspended,
				Payload: map[string]any{"suspended_at": session.SuspendedAt},
			})
		} else {
			hub.Broadcast(r.Context(), session.RoomID, ws.Event{
				Type: ws.EventPauseVoteUpdate,
				Payload: map[string]any{
					"votes":    result.Votes,
					"required": result.Required,
				},
			})
		}

		writeJSON(w, http.StatusOK, result)
	}
}

// POST /api/v1/sessions/{sessionID}/resume
func handleVoteResume(rt *runtime.Service, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}

		playerID, ok := sharedmw.PlayerIDFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, error_message.Unauthorized)
			return
		}

		result, err := rt.VoteResume(r.Context(), sessionID, playerID)
		if err != nil {
			switch {
			case errors.Is(err, runtime.ErrSessionNotFound):
				writeError(w, http.StatusNotFound, err.Error())
			case errors.Is(err, runtime.ErrGameOver):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, runtime.ErrNotSuspended):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, runtime.ErrNotParticipant):
				writeError(w, http.StatusForbidden, err.Error())
			default:
				writeError(w, http.StatusInternalServerError, "internal error")
			}
			return
		}

		session, _, _, err := rt.GetSessionAndState(r.Context(), sessionID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}

		if result.AllVoted {
			// last_move_at is the DB-authoritative moment the turn clock
			// restarts on resume (ResumeSession back-dates it by 60% of the
			// turn timeout). Use it instead of a fresh wall-clock reading
			// so the broadcast is deterministic and replayable.
			hub.Broadcast(r.Context(), session.RoomID, ws.Event{
				Type:    ws.EventSessionResumed,
				Payload: map[string]any{"resumed_at": session.LastMoveAt},
			})
			// A bot paused mid-turn had its move refused; resume it.
			rt.WakeBot(r.Context(), hub, sessionID)
		} else {
			hub.Broadcast(r.Context(), session.RoomID, ws.Event{
				Type: ws.EventResumeVoteUpdate,
				Payload: map[string]any{
					"votes":    result.Votes,
					"required": result.Required,
				},
			})
		}

		writeJSON(w, http.StatusOK, result)
	}
}

// maxForceCloseReasonLen matches maxLength in force_close_session.request.json.
const maxForceCloseReasonLen = 500

// DELETE /api/v1/sessions/{sessionID}
// Force-closes an unfinished session as an administrative abort (ended_by
// admin, unrated). Manager-only; requires a non-empty reason; 409 if already
// finished. Broadcasts room_closed so all clients can navigate away.
func handleForceCloseSession(rt *runtime.Service, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		var req struct {
			Reason string `json:"reason"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		reason := strings.TrimSpace(req.Reason)
		if reason == "" {
			writeError(w, http.StatusBadRequest, "reason is required")
			return
		}
		if utf8.RuneCountInString(reason) > maxForceCloseReasonLen {
			writeError(w, http.StatusBadRequest, "reason is too long")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())

		session, err := rt.ForceClose(r.Context(), sessionID, runtime.ForceCloseParams{ActorID: callerID, Reason: reason})
		if errors.Is(err, runtime.ErrSessionNotFound) {
			writeError(w, http.StatusNotFound, "session not found")
			return
		}
		if errors.Is(err, runtime.ErrGameOver) {
			writeError(w, http.StatusConflict, "session already finished")
			return
		}
		if err != nil {
			if errors.Is(err, runtime.ErrForceCloseNotApplied) {
				// Nothing was written: the admin's rate-limit token comes back.
				sharedmw.MarkRefundable(r)
			}
			writeError(w, http.StatusInternalServerError, "failed to close session")
			return
		}
		// ForceClose committed the audit:record task with the close.
		sharedmw.MarkAuditRecorded(r.Context())
		slog.InfoContext(r.Context(), "admin: session force-closed",
			"actor_id", callerID, "session_id", sessionID, "room_id", session.RoomID, "reason", logsafe.Value(reason))

		hub.Broadcast(r.Context(), session.RoomID, ws.Event{
			Type: ws.EventRoomClosed,
			Payload: map[string]any{
				"session_id": session.ID,
				"ended_by":   store.EndedByAdmin,
			},
		})

		w.WriteHeader(http.StatusNoContent)
	}
}
