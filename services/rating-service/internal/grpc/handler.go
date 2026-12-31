package grpchandler

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/rating-service/internal/store"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
)

// Handler implements ratingv1.RatingServiceServer.
type Handler struct {
	ratingv1.UnimplementedRatingServiceServer
	store store.Store
}

func New(st store.Store) *Handler {
	return &Handler{store: st}
}

func (h *Handler) GetRating(ctx context.Context, req *ratingv1.GetRatingRequest) (*ratingv1.GetRatingResponse, error) {
	if req.PlayerId == "" {
		return nil, status.Error(codes.InvalidArgument, "player_id is required")
	}
	if req.GameId == "" {
		return nil, status.Error(codes.InvalidArgument, "game_id is required")
	}

	playerID, err := uuid.Parse(req.PlayerId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid player_id: %v", err)
	}

	pr, err := h.store.GetRating(ctx, playerID, req.GameId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get rating: %v", err)
	}
	return toProto(pr), nil
}

// toProto converts a store.PlayerRating to the proto response type.
// MMR is included — callers are trusted services, not browser clients.
func toProto(pr *store.PlayerRating) *ratingv1.GetRatingResponse {
	return &ratingv1.GetRatingResponse{
		PlayerId:      pr.PlayerID.String(),
		GameId:        pr.GameID,
		Mmr:           pr.MMR,
		DisplayRating: pr.DisplayRating,
		GamesPlayed:   int32(pr.GamesPlayed),
		WinStreak:     int32(pr.WinStreak),
		LossStreak:    int32(pr.LossStreak),
	}
}
