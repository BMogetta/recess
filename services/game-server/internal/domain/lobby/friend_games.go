package lobby

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// ErrFriendsUnavailable is returned by ListFriendGames when the friends of
// the player cannot be read from user-service (or no lookup is configured).
var ErrFriendsUnavailable = errors.New("friends unavailable")

// ActivityFriends is what user-service reports for one player: the friends
// whose game activity the player may see, and every player in a block with
// the player either way.
type ActivityFriends struct {
	FriendIDs  []uuid.UUID
	BlockedIDs []uuid.UUID
}

// FriendLookup reads a player's ActivityFriends from user-service.
type FriendLookup func(ctx context.Context, playerID uuid.UUID) (ActivityFriends, error)

// WithFriends lets ListFriendGames read the player's friends. Without it
// ListFriendGames returns ErrFriendsUnavailable.
func WithFriends(lookup FriendLookup) Option {
	return func(s *Service) { s.friends = lookup }
}

// FriendGame is one friend's live game as the viewer may see it. RoomID is
// set only when the viewer may watch, so a room that cannot be watched never
// leaves game-server through this list.
type FriendGame struct {
	PlayerID  uuid.UUID  `json:"player_id"`
	GameID    string     `json:"game_id"`
	Watchable bool       `json:"watchable"`
	RoomID    *uuid.UUID `json:"room_id,omitempty"`
}

// ListFriendGames returns the live games of viewerID's friends. Friends who
// hide their online status, or share a block with the viewer, are never
// listed (user-service leaves them out). A game is watchable only when its
// room allows spectators, is public, is not ranked (ranked games are never
// watched while they run), seats nobody in a block with the viewer, and does
// not seat the viewer.
func (svc *Service) ListFriendGames(ctx context.Context, viewerID uuid.UUID) ([]FriendGame, error) {
	if svc.friends == nil {
		return nil, ErrFriendsUnavailable
	}
	af, err := svc.friends(ctx, viewerID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFriendsUnavailable, err)
	}
	if len(af.FriendIDs) == 0 {
		return []FriendGame{}, nil
	}

	blocked := make(map[uuid.UUID]bool, len(af.BlockedIDs))
	for _, id := range af.BlockedIDs {
		blocked[id] = true
	}
	friends := make([]uuid.UUID, 0, len(af.FriendIDs))
	for _, id := range af.FriendIDs {
		// Defense in depth: user-service already leaves blocked friends out.
		if id != viewerID && !blocked[id] {
			friends = append(friends, id)
		}
	}

	games, err := svc.store.ListPlayersInGame(ctx, friends)
	if err != nil {
		return nil, fmt.Errorf("ListFriendGames: %w", err)
	}
	out := make([]FriendGame, 0, len(games))
	for _, g := range games {
		fg := FriendGame{PlayerID: g.PlayerID, GameID: g.GameID}
		if watchable(g, viewerID, blocked) {
			roomID := g.RoomID
			fg.Watchable = true
			fg.RoomID = &roomID
		}
		out = append(out, fg)
	}
	return out, nil
}

func watchable(g store.PlayerInGame, viewerID uuid.UUID, blocked map[uuid.UUID]bool) bool {
	if !g.AllowSpectators || g.Private || g.Mode == store.SessionModeRanked {
		return false
	}
	for _, id := range g.SeatedPlayerIDs {
		if id == viewerID || blocked[id] {
			return false
		}
	}
	return true
}

// MaySpectate reports whether viewerID, who holds no seat, may watch a room
// that already allows spectators and is not ranked. seated lists every seated
// player and private is the room's room_visibility. The viewer is refused
// when any seated player is in a block with them (either way), and a private
// room is open only to a friend of a seated player (a friend who hides their
// online status does not count, as in ListFriendGames). Invitations are not
// consulted: a friendship is the only relation that opens a private room. It
// fails closed: ErrFriendsUnavailable when user-service cannot be read.
func (svc *Service) MaySpectate(ctx context.Context, viewerID uuid.UUID, seated []uuid.UUID, private bool) (bool, error) {
	if svc.friends == nil {
		return false, ErrFriendsUnavailable
	}
	af, err := svc.friends(ctx, viewerID)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrFriendsUnavailable, err)
	}
	blocked := make(map[uuid.UUID]bool, len(af.BlockedIDs))
	for _, id := range af.BlockedIDs {
		blocked[id] = true
	}
	friends := make(map[uuid.UUID]bool, len(af.FriendIDs))
	for _, id := range af.FriendIDs {
		friends[id] = true
	}
	friendSeated := false
	for _, id := range seated {
		if blocked[id] {
			return false, nil
		}
		if friends[id] {
			friendSeated = true
		}
	}
	return !private || friendSeated, nil
}
