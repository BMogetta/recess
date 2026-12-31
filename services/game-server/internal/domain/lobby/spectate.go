package lobby

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/recess/game-server/internal/platform/store"
)

// RoomAccess is what a caller may do with a room's live game: Participant
// when they hold a seat, SpectatorsAllowed when they may watch it (answered
// for this caller; never computed for a participant, who does not need it).
type RoomAccess struct {
	Participant       bool
	SpectatorsAllowed bool
}

// MayRead reports whether the caller may follow the live game at all.
func (a RoomAccess) MayRead() bool { return a.Participant || a.SpectatorsAllowed }

// RoomAccessFor applies the spectator rules to roomID for viewerID: the
// room must allow spectators, its game must not be ranked (by room setting
// or by the active session's mode), and MaySpectate must admit the viewer.
// Errors fail closed; ErrFriendsUnavailable means user-service could not be
// read, any other error is a store failure.
func (svc *Service) RoomAccessFor(ctx context.Context, roomID, viewerID uuid.UUID) (RoomAccess, error) {
	return svc.access(ctx, roomID, viewerID, nil)
}

// SessionAccessFor is RoomAccessFor for one session: the session's own mode
// decides whether it is ranked, instead of the room's active session.
func (svc *Service) SessionAccessFor(ctx context.Context, session store.GameSession, viewerID uuid.UUID) (RoomAccess, error) {
	return svc.access(ctx, session.RoomID, viewerID, &session)
}

func (svc *Service) access(ctx context.Context, roomID, viewerID uuid.UUID, session *store.GameSession) (RoomAccess, error) {
	players, err := svc.store.ListRoomPlayers(ctx, roomID)
	if err != nil {
		return RoomAccess{}, fmt.Errorf("list room players: %w", err)
	}
	var access RoomAccess
	for _, p := range players {
		if p.PlayerID == viewerID {
			access.Participant = true
			break
		}
	}

	settings, err := svc.store.GetRoomSettings(ctx, roomID)
	if err != nil {
		return RoomAccess{}, fmt.Errorf("get room settings: %w", err)
	}

	// A ranked game is never watched while it runs, whatever the room's
	// allow_spectators setting: a spectator could relay the game to a player.
	ranked := settings["session_mode"] == string(store.SessionModeRanked)
	switch {
	case ranked:
		// The room setting already decides; no session lookup needed.
	case session != nil:
		ranked = session.Mode == store.SessionModeRanked
	default:
		active, err := svc.store.GetActiveSessionByRoom(ctx, roomID)
		switch {
		case err == nil:
			ranked = active.Mode == store.SessionModeRanked
		case !errors.Is(err, pgx.ErrNoRows):
			return RoomAccess{}, fmt.Errorf("get active session: %w", err)
		}
	}

	allowed := settings["allow_spectators"] == "yes" && !ranked
	// A participant never needs the user-service lookup, so an outage there
	// never keeps a player out of their own room.
	if allowed && !access.Participant {
		seated := make([]uuid.UUID, len(players))
		for i, p := range players {
			seated[i] = p.PlayerID
		}
		private := settings["room_visibility"] == "private"
		allowed, err = svc.MaySpectate(ctx, viewerID, seated, private)
		if err != nil {
			return RoomAccess{}, err
		}
	}
	access.SpectatorsAllowed = allowed
	return access, nil
}
