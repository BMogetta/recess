// Package ws defines the client-facing WebSocket event contract shared between
// the game-server (publisher) and ws-gateway (subscriber/fan-out).
//
// These types are distinct from shared/events, which defines inter-service
// async events that never go directly to the browser.
package ws

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

// EventType identifies the kind of server-sent event delivered to clients.
type EventType string

const (
	EventMoveApplied          EventType = "move_applied"
	EventGameOver             EventType = "game_over"
	EventPlayerJoined         EventType = "player_joined"
	EventPlayerLeft           EventType = "player_left"
	EventOwnerChanged         EventType = "owner_changed"
	EventRoomClosed           EventType = "room_closed"
	EventGameStarted          EventType = "game_started"
	EventRematchVote          EventType = "rematch_vote"
	EventGameReady            EventType = "game_ready"
	EventPlayerReady          EventType = "player_ready"
	EventRematchReady         EventType = "rematch_ready"
	EventSettingUpdated       EventType = "setting_updated"
	EventSpectatorJoined      EventType = "spectator_joined"
	EventSpectatorLeft        EventType = "spectator_left"
	EventPresenceUpdate       EventType = "presence_update"
	EventChatMessage          EventType = "chat_message"
	EventChatMessageHidden    EventType = "chat_message_hidden"
	EventDMReceived           EventType = "dm_received"
	EventDMRead               EventType = "dm_read"
	EventPauseVoteUpdate      EventType = "pause_vote_update"
	EventSessionSuspended     EventType = "session_suspended"
	EventResumeVoteUpdate     EventType = "resume_vote_update"
	EventSessionResumed       EventType = "session_resumed"
	EventQueueJoined          EventType = "queue_joined"
	EventQueueLeft            EventType = "queue_left"
	EventMatchFound           EventType = "match_found"
	EventMatchCancelled       EventType = "match_cancelled"
	EventMatchReady           EventType = "match_ready"
	EventNotificationReceived EventType = "notification_received"
	EventBroadcast            EventType = "broadcast"
	// EventQuickReaction is a preset reaction a player sent during a game
	// (game-server POST /api/v1/sessions/{id}/reactions). Spectators get it
	// too; the frontend hides reactions from players the viewer muted or
	// blocked.
	EventQuickReaction EventType = "quick_reaction"
	// EventSimultaneousCommit tells the room that a player committed a move
	// in a simultaneous phase that still waits for others. It carries who
	// committed and who is still pending, never the move itself
	// (defs/simultaneous_commit_event.json).
	EventSimultaneousCommit EventType = "simultaneous_commit"

	// EventRoomUnsubscribed is sent by ws-gateway when it drops a socket's
	// room subscription because the player may no longer see the room
	// (left it, or spectators were switched off).
	EventRoomUnsubscribed EventType = "room_unsubscribed"
)

// Close codes ws-gateway sends when it ends a socket: the private range
// (4000-4999) plus the registered 1012.
const (
	// CloseTokenExpired: the access token the socket was opened with reached
	// its exp. The client refreshes and reconnects.
	CloseTokenExpired = 4001
	// CloseSessionRevoked: the socket's refresh token family was revoked
	// (logout, refresh token reuse, role change) or the player was banned.
	// The client must not reconnect with the same session.
	CloseSessionRevoked = 4003
	// CloseServiceRestart (RFC 6455 "Service Restart"): the replica is
	// shutting down. The session is still valid: the client reconnects after
	// a short random delay, lands on another replica and resubscribes.
	CloseServiceRestart = 1012
	// CloseRateLimited: the client kept sending messages over the
	// per-socket rate after the extra ones were dropped. The client may
	// reconnect after its normal backoff.
	CloseRateLimited = 4029
)

// SpectatorBlocklist lists events that must never be delivered to spectators.
var SpectatorBlocklist = map[EventType]bool{
	EventRematchVote:      true,
	EventPauseVoteUpdate:  true,
	EventSessionSuspended: true,
	EventResumeVoteUpdate: true,
	EventSessionResumed:   true,
}

// Event is the envelope sent to WebSocket clients.
type Event struct {
	Type    EventType `json:"type"`
	Payload any       `json:"payload"`
}

// FilteredEnvelope is the Redis message wrapper for room channels.
// Spectators is true when the message should be delivered to spectators only.
// Participants is true when it should be delivered to participants (seated
// players) only, never to spectators: ws-gateway uses it for presence of a
// player who hides their online status. A gateway that predates the field
// delivers such a message to everyone.
// Trace optionally carries the publisher's W3C trace context (see
// shared/tracing); ws-gateway uses it to continue the trace and never
// forwards it to clients.
type FilteredEnvelope struct {
	Spectators   bool              `json:"s,omitempty"`
	Participants bool              `json:"p,omitempty"`
	Data         json.RawMessage   `json:"d"`
	Trace        map[string]string `json:"t,omitempty"`
}

// RoomChannelKey returns the Redis pub/sub channel for room-scoped events.
func RoomChannelKey(roomID uuid.UUID) string {
	return fmt.Sprintf("ws:room:%s", roomID)
}

// PlayerChannelKey returns the Redis pub/sub channel for player-scoped events.
func PlayerChannelKey(playerID uuid.UUID) string {
	return fmt.Sprintf("ws:player:%s", playerID)
}
