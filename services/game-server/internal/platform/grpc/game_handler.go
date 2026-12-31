package grpchandler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
		if errors.Is(err, lobby.ErrCooperativeRanked) || errors.Is(err, lobby.ErrSoloRanked) {
			return nil, status.Errorf(codes.FailedPrecondition, "start game: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "start game: %v", err)
	}

	// The session outlives this RPC: keep the trace, drop the cancellation.
	h.rt.StartSession(context.WithoutCancel(ctx), session, h.hub, runtime.DefaultReadyTimeout)

	slog.Info("grpc: session started", "room_id", roomID, "session_id", session.ID, "mode", mode)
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

	players, err := h.st.ListRoomPlayers(ctx, roomID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list room players: %v", err)
	}

	isParticipant := false
	for _, p := range players {
		if p.PlayerID == playerID {
			isParticipant = true
			break
		}
	}

	settings, err := h.st.GetRoomSettings(ctx, roomID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get room settings: %v", err)
	}

	// A ranked room is never watched while it runs, whatever its
	// allow_spectators setting: a spectator could relay the game to a player.
	ranked := settings["session_mode"] == string(store.SessionModeRanked)
	if !ranked {
		session, err := h.st.GetActiveSessionByRoom(ctx, roomID)
		switch {
		case err == nil:
			ranked = session.Mode == store.SessionModeRanked
		case !errors.Is(err, pgx.ErrNoRows):
			// Fail closed: ws-gateway refuses the socket when this call errors.
			return nil, status.Errorf(codes.Internal, "get active session: %v", err)
		}
	}

	allowed := settings["allow_spectators"] == "yes" && !ranked
	// spectators_allowed answers for this caller. A participant never needs
	// it, so the user-service lookup is skipped for them and an outage there
	// never keeps a player out of their own room.
	if allowed && !isParticipant {
		seated := make([]uuid.UUID, len(players))
		for i, p := range players {
			seated[i] = p.PlayerID
		}
		private := settings["room_visibility"] == "private"
		allowed, err = h.lobbySvc.MaySpectate(ctx, playerID, seated, private)
		if err != nil {
			// Fail closed: ws-gateway refuses the socket when this call errors.
			return nil, status.Errorf(codes.Unavailable, "check spectator access: %v", err)
		}
	}

	return &gamev1.IsParticipantResponse{
		IsParticipant:     isParticipant,
		SpectatorsAllowed: allowed,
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
