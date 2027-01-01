package grpchandler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/ws"
	gamev1 "github.com/recess/shared/proto/game/v1"
)

// startGameTimeout bounds StartGame in StartSession, which runs detached
// from the caller's cancellation.
const startGameTimeout = 10 * time.Second

// detachedStartContext keeps ctx's values (trace) but not its cancellation or
// deadline, bounded by startGameTimeout instead.
func detachedStartContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), startGameTimeout)
}

// GameHandler implements gamev1.GameServiceServer.
// StartSession is called by match-service after CreateRankedRoom.
// IsParticipant (room connect and hub revalidation) and GetRoomPlayers
// (presence snapshot on connect) are called by ws-gateway.
type GameHandler struct {
	gamev1.UnimplementedGameServiceServer
	lobbySvc *lobby.Service
	rt       *runtime.Service
	st       store.Store
	hub      *ws.Hub
}

func NewGameHandler(lobbySvc *lobby.Service, rt *runtime.Service, st store.Store, hub *ws.Hub) *GameHandler {
	return &GameHandler{lobbySvc: lobbySvc, rt: rt, st: st, hub: hub}
}

func (h *GameHandler) StartSession(ctx context.Context, req *gamev1.StartSessionRequest) (*gamev1.StartSessionResponse, error) {
	if req.RoomId == "" {
		return nil, status.Error(codes.InvalidArgument, "room_id is required")
	}

	roomID, err := uuid.Parse(req.RoomId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid room_id: %v", err)
	}

	room, err := h.st.GetRoom(ctx, roomID)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "room not found: %v", err)
	}

	mode := store.SessionModeCasual
	if req.Mode == "ranked" {
		mode = store.SessionModeRanked
	}

	// The caller giving up (its deadline) must not stop the start halfway:
	// cut after the session insert, it would leave a session row whose
	// runtime never starts. CancelRankedRoom reports a session that finished
	// starting this way, so match-service can still hand it to the players.
	startCtx, cancel := detachedStartContext(ctx)
	defer cancel()
	session, err := h.lobbySvc.StartGame(startCtx, roomID, room.OwnerID, mode)
	if err != nil {
		// The room's one active session already exists: a repeated start,
		// or one that lost the race to another start. AlreadyExists keeps it
		// apart from a real failure (Internal) and from a start that can
		// never succeed (FailedPrecondition), so the caller can look the
		// running session up instead of giving the match up.
		if errors.Is(err, lobby.ErrGameAlreadyStarted) {
			return nil, status.Errorf(codes.AlreadyExists, "start game: %v", err)
		}
		if errors.Is(err, lobby.ErrCooperativeRanked) || errors.Is(err, lobby.ErrSoloRanked) ||
			errors.Is(err, lobby.ErrRankedRoom) {
			return nil, status.Errorf(codes.FailedPrecondition, "start game: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "start game: %v", err)
	}

	// The session outlives this RPC: keep the trace, drop the cancellation.
	h.rt.StartSession(context.WithoutCancel(ctx), session, h.hub, runtime.DefaultReadyTimeout)

	slog.InfoContext(startCtx, "grpc: session started", "room_id", roomID, "session_id", session.ID, "mode", mode)
	return &gamev1.StartSessionResponse{SessionId: session.ID.String()}, nil
}

func (h *GameHandler) IsParticipant(ctx context.Context, req *gamev1.IsParticipantRequest) (*gamev1.IsParticipantResponse, error) {
	if req.RoomId == "" || req.PlayerId == "" {
		return nil, status.Error(codes.InvalidArgument, "room_id and player_id are required")
	}

	roomID, err := uuid.Parse(req.RoomId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid room_id: %v", err)
	}
	playerID, err := uuid.Parse(req.PlayerId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid player_id: %v", err)
	}

	// Same rules as the session read routes (lobby.RoomAccessFor). Every
	// error fails closed: ws-gateway refuses the socket when this call errors.
	access, err := h.lobbySvc.RoomAccessFor(ctx, roomID, playerID)
	if err != nil {
		if errors.Is(err, lobby.ErrFriendsUnavailable) {
			return nil, status.Errorf(codes.Unavailable, "check spectator access: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "room access: %v", err)
	}

	return &gamev1.IsParticipantResponse{
		IsParticipant:     access.Participant,
		SpectatorsAllowed: access.SpectatorsAllowed,
	}, nil
}

func (h *GameHandler) GetRoomPlayers(ctx context.Context, req *gamev1.GetRoomPlayersRequest) (*gamev1.GetRoomPlayersResponse, error) {
	if req.RoomId == "" {
		return nil, status.Error(codes.InvalidArgument, "room_id is required")
	}
	roomID, err := uuid.Parse(req.RoomId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid room_id: %v", err)
	}

	players, err := h.st.ListRoomPlayers(ctx, roomID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list room players: %v", err)
	}

	ids := make([]string, len(players))
	for i, p := range players {
		ids[i] = p.PlayerID.String()
	}

	return &gamev1.GetRoomPlayersResponse{PlayerIds: ids}, nil
}
