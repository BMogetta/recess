package grpchandler

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
)

// staleRankedRoomAge is how old an unstarted ranked room must be before
// CreateRankedRoom treats it as left over from a failed start. Creating the
// room and starting its session take milliseconds; a new proposal for the
// same players takes several seconds, so this cannot hit a start in flight.
const staleRankedRoomAge = 10 * time.Second

// LobbyHandler implements lobbyv1.LobbyServiceServer.
// CreateRankedRoom is called by match-service after both players accept a
// match, and CancelRankedRoom when that match's session could not start.
type LobbyHandler struct {
	lobbyv1.UnimplementedLobbyServiceServer
	lobbySvc *lobby.Service
	st       store.Store
}

func NewLobbyHandler(lobbySvc *lobby.Service, st store.Store) *LobbyHandler {
	return &LobbyHandler{lobbySvc: lobbySvc, st: st}
}

func (h *LobbyHandler) CreateRankedRoom(ctx context.Context, req *lobbyv1.CreateRankedRoomRequest) (*lobbyv1.CreateRankedRoomResponse, error) {
	if req.PlayerAId == "" || req.PlayerBId == "" || req.GameId == "" {
		return nil, status.Error(codes.InvalidArgument, "player_a_id, player_b_id, and game_id are required")
	}

	if err := h.lobbySvc.CheckRankable(req.GameId); err != nil {
		if errors.Is(err, lobby.ErrCooperativeRanked) {
			return nil, status.Errorf(codes.FailedPrecondition,
				"game %q is cooperative and cannot be played ranked: set RANKED_GAME_ID to a competitive game", req.GameId)
		}
		return nil, status.Errorf(codes.NotFound, "game %q not found", req.GameId)
	}

	playerA, err := uuid.Parse(req.PlayerAId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid player_a_id: %v", err)
	}
	playerB, err := uuid.Parse(req.PlayerBId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid player_b_id: %v", err)
	}

	// A previous ranked match whose StartSession failed leaves its room in
	// waiting state when CancelRankedRoom did not get through either, and
	// match-service has already re-queued both players.
	// Clear it now rather than failing every new match until the reaper runs.
	if _, err := h.st.DeleteUnstartedRankedRooms(ctx, []uuid.UUID{playerA, playerB}, staleRankedRoomAge); err != nil {
		return nil, status.Errorf(codes.Internal, "clear stale ranked rooms: %v", err)
	}

	roomView, err := h.lobbySvc.CreateRoom(ctx, req.GameId, playerA, nil)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "create room: %v", err)
	}

	if err := h.st.AddPlayerToRoom(ctx, roomView.Room.ID, playerB, 1); err != nil {
		return nil, status.Errorf(codes.Internal, "add player b to room: %v", err)
	}

	if err := h.st.SetRoomSetting(ctx, roomView.Room.ID, "session_mode", string(store.SessionModeRanked)); err != nil {
		return nil, status.Errorf(codes.Internal, "set session_mode: %v", err)
	}

	return &lobbyv1.CreateRankedRoomResponse{
		RoomId:   roomView.Room.ID.String(),
		RoomCode: roomView.Room.Code,
	}, nil
}

// CancelRankedRoom is called by match-service when StartSession failed after
// CreateRankedRoom, so the room stops keeping its players busy right away
// instead of when the reaper runs. Only a ranked room that is still waiting
// and has no session is deleted: a room whose session did start is never
// touched, and a repeated call (the room is already gone) answers
// cancelled=false instead of failing.
//
// When the room was not cancelled because its ranked session started (a
// StartSession whose caller gave up on its deadline can still finish), the
// answer carries that session's id, so match-service treats the match as
// started instead of re-queueing players who have a game waiting.
func (h *LobbyHandler) CancelRankedRoom(ctx context.Context, req *lobbyv1.CancelRankedRoomRequest) (*lobbyv1.CancelRankedRoomResponse, error) {
	roomID, err := uuid.Parse(req.RoomId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid room_id: %v", err)
	}
	cancelled, err := h.st.CancelUnstartedRankedRoom(ctx, roomID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "cancel ranked room: %v", err)
	}
	if cancelled {
		return &lobbyv1.CancelRankedRoomResponse{Cancelled: true}, nil
	}
	session, err := h.st.GetActiveSessionByRoom(ctx, roomID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return &lobbyv1.CancelRankedRoomResponse{}, nil
	case err != nil:
		return nil, status.Errorf(codes.Internal, "look up session of ranked room: %v", err)
	case session.Mode != store.SessionModeRanked:
		return &lobbyv1.CancelRankedRoomResponse{}, nil
	}
	return &lobbyv1.CancelRankedRoomResponse{SessionId: session.ID.String()}, nil
}
