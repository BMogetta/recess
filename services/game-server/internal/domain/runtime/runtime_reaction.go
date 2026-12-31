package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// ErrUnknownReaction is returned for a reaction outside QuickReactions.
var ErrUnknownReaction = errors.New("unknown reaction")

// QuickReactions is the preset reaction set, the enum of
// shared/schemas/defs/quick_reaction_kind.json. Request validation already
// refuses anything else; the runtime checks again so no caller can put free
// text on other players' screens.
var QuickReactions = []string{"hello", "good_game", "nice_move", "wow", "oops", "thanks"}

// Reaction is one quick reaction, the payload of the quick_reaction event.
// Reactions are not stored: they are shown for a few seconds and gone.
type Reaction struct {
	ReactionID uuid.UUID `json:"reaction_id"`
	SessionID  uuid.UUID `json:"session_id"`
	PlayerID   uuid.UUID `json:"player_id"`
	Reaction   string    `json:"reaction"`
	SentAt     time.Time `json:"sent_at"`
	// RoomID is the room channel the reaction goes to; not part of the payload.
	RoomID uuid.UUID `json:"-"`
}

// React checks that playerID may send reaction in the session and returns the
// reaction to broadcast. Only seated players who are still in the session may
// react (spectators and players who surrendered out may not). A finished
// session still takes reactions, so players can say "good game" on the
// result screen.
func (svc *Service) React(ctx context.Context, sessionID, playerID uuid.UUID, reaction string) (Reaction, error) {
	if !slices.Contains(QuickReactions, reaction) {
		return Reaction{}, ErrUnknownReaction
	}
	session, err := svc.store.GetGameSession(ctx, sessionID)
	if err != nil {
		return Reaction{}, ErrSessionNotFound
	}
	players, err := svc.store.ListRoomPlayers(ctx, session.RoomID)
	if err != nil {
		return Reaction{}, fmt.Errorf("React: list players: %w", err)
	}
	seated := slices.ContainsFunc(players, func(p store.RoomPlayer) bool { return p.PlayerID == playerID })
	if !seated {
		return Reaction{}, ErrNotParticipant
	}
	// Not withdrawnPlayers, which logs and returns nil on error: this is an
	// authorization check, so a failed read refuses the reaction.
	withdrawn, err := svc.store.ListWithdrawals(ctx, sessionID)
	if err != nil {
		return Reaction{}, fmt.Errorf("React: list withdrawals: %w", err)
	}
	if slices.Contains(withdrawn, playerID) {
		return Reaction{}, ErrNotParticipant
	}
	return Reaction{
		ReactionID: uuid.New(),
		SessionID:  sessionID,
		PlayerID:   playerID,
		Reaction:   reaction,
		SentAt:     time.Now().UTC(),
		RoomID:     session.RoomID,
	}, nil
}
