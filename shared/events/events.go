// Package events holds the payload structs of the async contracts between
// services. One package covers all three async transports:
//
//   - Redis Streams: fan-out events, each consuming service reads every
//     event once across its replicas through its consumer group
//     (game.session.finished, player.banned).
//   - Asynq: point-to-point tasks on a per-service queue
//     (notification:friendship-requested, notification:friendship-accepted,
//     notification:achievement-unlocked on queue "notification";
//     audit:record on queue "user").
//   - Redis Pub/Sub: messages every subscribed replica must see
//     (player.session.revoked, admin.broadcast.sent, and player.unbanned,
//     which has no consumer today).
//
// Conventions:
//   - Stream and channel names follow {domain}.{entity}.{verb}; Asynq task
//     types follow {consumer}:{name}.
//   - Every payload embeds Meta: event_id, occurred_at, version.
//   - Payloads are JSON, one Go struct per event or task.
//   - Breaking changes need a new name, for example game.session.finished.v2.
//
// Ownership (producer -> payload):
//
//	game-server  -> game.session.finished (Stream), audit:record (Asynq)
//	chat-service -> audit:record (Asynq)
//	user-service -> player.banned (Stream), notification:* (Asynq),
//	                admin.broadcast.sent, player.unbanned,
//	                player.session.revoked (Pub/Sub)
//	auth-service -> player.session.revoked (Pub/Sub)
//
// shared/contracts.md is the full contract map. These structs are internal
// and never reach the browser; client-facing WebSocket events are separate.

package events

import "time"

// ─── Metadata ────────────────────────────────────────────────────────────────

// Meta is embedded in every event for tracing and idempotency.
type Meta struct {
	EventID    string    `json:"event_id"`    // UUID — idempotency key for consumers
	OccurredAt time.Time `json:"occurred_at"` // when the event happened
	Version    int       `json:"version"`     // schema version, starts at 1
	// Trace is the publisher's W3C trace context (shared/tracing.Inject).
	// Set only on Redis Pub/Sub events; Streams and Asynq carry it outside
	// the payload. Optional: consumers must accept events without it.
	Trace map[string]string `json:"trace,omitempty"`
}

// ─── game-server events ──────────────────────────────────────────────────────

// Stream: game.session.finished
// Published by: game-server when a session ends with a result.
// Consumers:
//
//	rating-service → update ratings + rating_history (ranked, not aborted, not cooperative)
//	                 (aborted: ended_by ready_timeout or admin, see Aborted)
//	user-service   → achievement progress (not aborted)
//	match-service  → clear the players' queue:in_session guard
type GameSessionFinished struct {
	Meta
	SessionID    string          `json:"session_id"`
	ResultID     string          `json:"result_id"`
	RoomID       string          `json:"room_id"`
	GameID       string          `json:"game_id"`
	Mode         string          `json:"mode"`      // "casual" | "ranked"
	EndedBy      string          `json:"ended_by"`  // "win" | "draw" | "forfeit" | "timeout" | "ready_timeout" | "admin"
	WinnerID     string          `json:"winner_id"` // empty string if draw or suspended
	IsDraw       bool            `json:"is_draw"`
	DurationSecs int             `json:"duration_secs"`
	MoveCount    int             `json:"move_count"`
	Players      []SessionPlayer `json:"players"`
	// Cooperative marks a session played against the game: a cooperative
	// game (every player on one team) or a solo session (see Solo).
	// WinnerID is empty, IsDraw is false, Team holds the shared result and
	// each player's Outcome is OutcomeCooperative (OutcomeForfeit for one
	// who surrendered). Omitted for competitive games, so consumers that
	// predate it see an unknown outcome string and nothing else changes.
	Cooperative bool        `json:"cooperative,omitempty"`
	Team        *TeamResult `json:"team,omitempty"`
	// Solo marks a session one player played alone against the game, under
	// the game's solo rules. It comes with Cooperative and Team, so a
	// consumer that only knows cooperative sessions handles it correctly,
	// except after an admin force-close (EndedByAdmin: aborted, no team, as
	// for a cooperative game). Omitted for every other session.
	Solo bool `json:"solo,omitempty"`
	// SurrenderedPlayerIDs lists the players who surrendered, earliest
	// first; each one's Outcome is OutcomeForfeit. In a competitive game of
	// three or more players a surrender removes the player and the others
	// play on, so the session can end later, by any rule, with several
	// entries. Omitted when nobody surrendered.
	SurrenderedPlayerIDs []string `json:"surrendered_player_ids,omitempty"`
}

// TeamResult is the shared result of a session against the game.
type TeamResult struct {
	Outcome  string `json:"outcome"` // "victory" | "defeat" | "completed"
	Score    int    `json:"score"`
	MaxScore int    `json:"max_score"`
}

// Per-player outcomes in SessionPlayer.Outcome.
const (
	OutcomeWin     = "win"
	OutcomeLoss    = "loss"
	OutcomeDraw    = "draw"
	OutcomeForfeit = "forfeit"
	// OutcomeCooperative: the player played against the game, on the team
	// of a cooperative session or alone in a solo session. They did not
	// win or lose; see Team.
	OutcomeCooperative = "cooperative"
	// OutcomeAborted: an admin force-closed the session (EndedByAdmin).
	// Nobody won or lost.
	OutcomeAborted = "aborted"
)

// EndedByReadyTimeout marks a session that never started because not every
// player readied up in time. Like an aborted game on chess sites or a match
// nobody accepted in queue-based games, it is not rated and earns nothing,
// whoever failed to show. Punishing no-shows belongs to matchmaking, not MMR.
const EndedByReadyTimeout = "ready_timeout"

// EndedByAdmin marks a session an admin force-closed. Every player's outcome
// is OutcomeAborted and WinnerID is empty: the session is not rated and
// earns nothing, whatever the board looked like.
const EndedByAdmin = "admin"

// Aborted reports whether the session counts for nobody: it ended before
// play started (EndedByReadyTimeout) or an admin force-closed it
// (EndedByAdmin). rating-service and user-service skip aborted sessions.
func (e GameSessionFinished) Aborted() bool {
	return e.EndedBy == EndedByReadyTimeout || e.EndedBy == EndedByAdmin
}

// IsCooperative reports whether the session was played against the game: a
// cooperative game or a solo session. It also accepts an event that carries
// only cooperative outcomes, so a producer that forgets the marker still
// cannot get a team session rated.
func (e GameSessionFinished) IsCooperative() bool {
	if e.Cooperative || e.Solo || e.Team != nil {
		return true
	}
	for _, p := range e.Players {
		if p.Outcome == OutcomeCooperative {
			return true
		}
	}
	return false
}

type SessionPlayer struct {
	PlayerID string `json:"player_id"`
	Seat     int    `json:"seat"`
	Outcome  string `json:"outcome"` // "win" | "loss" | "draw" | "forfeit" | "cooperative" | "aborted"
	// Rank is the player's final placement, 1 for the best; tied players
	// share a rank. A player who surrendered is placed below everyone still
	// playing at that moment, so the earliest surrender is last. Omitted (0)
	// for cooperative and aborted sessions, which have no placement.
	Rank int `json:"rank,omitempty"`
}

// ─── user-service events ──────────────────────────────────────────────────────

// Stream: player.banned
// Published by: user-service when a ban is issued.
// Consumer groups:
//
//	auth-service         → revoke every refresh token family, publish player.session.revoked
//	match-service        → leave the queue, cancel a pending proposal, block enqueue
//	notification-service → create a ban_issued notification
type PlayerBanned struct {
	Meta
	PlayerID  string  `json:"player_id"`
	BanID     string  `json:"ban_id"`
	BannedBy  string  `json:"banned_by"`
	Reason    string  `json:"reason"`
	ExpiresAt *string `json:"expires_at"` // nil = permanent, RFC3339 if temporary
}

// Channel (Pub/Sub): player.unbanned
// Published by: user-service when a ban is lifted.
// Consumers: none today.
type PlayerUnbanned struct {
	Meta
	PlayerID string `json:"player_id"`
	BanID    string `json:"ban_id"`
	LiftedBy string `json:"lifted_by"`
}

// Asynq task: notification:friendship-requested (queue "notification")
// Published by: user-service when a friend request is sent.
// Consumer:
//
//	notification-service → friend_request notification to the addressee
type FriendshipRequested struct {
	Meta
	RequesterID       string `json:"requester_id"`
	RequesterUsername string `json:"requester_username"`
	AddresseeID       string `json:"addressee_id"`
}

// Asynq task: notification:friendship-accepted (queue "notification")
// Published by: user-service when a friend request is accepted.
// Consumer:
//
//	notification-service → friend_request_accepted notification to the requester
type FriendshipAccepted struct {
	Meta
	RequesterID       string `json:"requester_id"`
	AddresseeID       string `json:"addressee_id"`
	AddresseeUsername string `json:"addressee_username"` // username of who accepted
}

// ─── admin events ────────────────────────────────────────────────────────────

// Channel (Pub/Sub): admin.broadcast.sent
// Published by: user-service when an admin sends a broadcast message.
// Consumers:
//
//	ws-gateway → fan out to ALL connected WebSocket clients
type AdminBroadcastSent struct {
	Meta
	Message       string `json:"message"`
	BroadcastType string `json:"broadcast_type"` // "info" | "warning"
	SentBy        string `json:"sent_by"`        // admin player_id
}

// ─── achievement events ──────────────────────────────────────────────────────

// Asynq task: notification:achievement-unlocked (queue "notification")
// Published by: user-service when a player unlocks or tiers up an
// achievement, through its task outbox (users.task_outbox).
// Consumer:
//
//	notification-service → achievement_unlocked notification + WS push
type AchievementUnlocked struct {
	Meta
	PlayerID       string `json:"player_id"`
	AchievementKey string `json:"achievement_key"`
	Tier           int    `json:"tier"`
	TierName       string `json:"tier_name"`
}

// ─── auth-service events ──────────────────────────────────────────────────────

// Channel (Pub/Sub): player.session.revoked
// Published by: auth-service when it revokes a refresh token family (logout,
// refresh token reuse, or every family of a player on player.banned), and by
// user-service for every family of a player whose role changed or whose
// allow-list entry was removed.
// Consumers:
//
//	ws-gateway → close the sockets opened with that family, or every socket
//	of the player when SessionID is empty (ban)
type PlayerSessionRevoked struct {
	Meta
	PlayerID  string `json:"player_id"`
	SessionID string `json:"session_id"` // revoked family (sid); empty = every family of the player
	Reason    string `json:"reason"`     // "logout" | "refresh_reuse" | "banned" | "role_changed" | "invite_removed"
}

// ─── audit tasks ─────────────────────────────────────────────────────────────

// Asynq task: audit:record (queue "user")
// Published by: game-server (session force-close) and chat-service (room
// message hidden, owner reading another player's DMs), from their task
// outbox (shared/taskoutbox).
// Consumer:
//
//	user-service → one admin.audit_logs row, deduplicated on event_id
//
// event_id identifies the audit row, not the task: dm_read tasks for the
// pages of one owner access share it and fold into one row, while each task
// keeps its own outbox/Asynq ID. Consumers must not drop a task just because
// its event_id was seen before (see shared/contracts.md, audit:record).
type AuditRecord struct {
	Meta
	Service    string         `json:"service"`  // producing service, e.g. "game-server"
	ActorID    string         `json:"actor_id"` // UUID of the admin who acted
	Action     string         `json:"action"`   // e.g. "session_force_closed"
	TargetType string         `json:"target_type"`
	TargetID   string         `json:"target_id"`
	Reason     string         `json:"reason,omitempty"` // the admin's stated reason, when the action takes one
	Details    map[string]any `json:"details,omitempty"`
}

// TaskAuditRecord is the Asynq task type of AuditRecord.
const TaskAuditRecord = "audit:record"

// QueueUser is the Asynq queue user-service serves.
const QueueUser = "user"
