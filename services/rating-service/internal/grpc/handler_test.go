package grpchandler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// --- mock store --------------------------------------------------------------

type mockStore struct {
	ratings     map[uuid.UUID]*store.PlayerRating
	leaderboard []*store.LeaderboardRow
	lbCount     int
}

func (m *mockStore) Ping(context.Context) error { return nil }

func newMockStore() *mockStore {
	return &mockStore{ratings: make(map[uuid.UUID]*store.PlayerRating)}
}

func (m *mockStore) GetRating(_ context.Context, playerID uuid.UUID, gameID string) (*store.PlayerRating, error) {
	if pr, ok := m.ratings[playerID]; ok {
		return pr, nil
	}
	return &store.PlayerRating{PlayerID: playerID, GameID: gameID, MMR: 1500, DisplayRating: 1500}, nil
}

func (m *mockStore) GetLeaderboard(_ context.Context, _ string, limit, offset, _ int, _ bool) ([]*store.LeaderboardRow, error) {
	end := offset + limit
	if end > len(m.leaderboard) {
		end = len(m.leaderboard)
	}
	if offset >= len(m.leaderboard) {
		return nil, nil
	}
	return m.leaderboard[offset:end], nil
}

func (m *mockStore) ListMMRHistory(context.Context, uuid.UUID, string) ([]store.MMRPoint, error) {
	return []store.MMRPoint{}, nil
}

func (m *mockStore) CountLeaderboard(_ context.Context, _ string, _ int, _ bool) (int, error) {
	return m.lbCount, nil
}

func (m *mockStore) UpsertRatings(_ context.Context, _ []*store.PlayerRating, _ []store.HistoryEntry) error {
	return nil
}

func (m *mockStore) ApplyRatings(_ context.Context, _ string, _ []uuid.UUID, _ store.RatingUpdateFunc) error {
	return nil
}

// --- GetRating ---------------------------------------------------------------

func TestGetRating_Default(t *testing.T) {
	h := New(newMockStore())

	resp, err := h.GetRating(context.Background(), &ratingv1.GetRatingRequest{
		PlayerId: uuid.NewString(),
		GameId:   "tictactoe",
	})
	if err != nil {
		t.Fatalf("GetRating: %v", err)
	}
	if resp.Mmr != 1500 {
		t.Errorf("expected default MMR 1500, got %f", resp.Mmr)
	}
}

func TestGetRating_Existing(t *testing.T) {
	ms := newMockStore()
	pid := uuid.New()
	ms.ratings[pid] = &store.PlayerRating{
		PlayerID: pid, GameID: "tictactoe", MMR: 1650, DisplayRating: 1640, GamesPlayed: 10, WinStreak: 3,
	}
	h := New(ms)

	resp, err := h.GetRating(context.Background(), &ratingv1.GetRatingRequest{
		PlayerId: pid.String(),
		GameId:   "tictactoe",
	})
	if err != nil {
		t.Fatalf("GetRating: %v", err)
	}
	if resp.Mmr != 1650 {
		t.Errorf("expected MMR 1650, got %f", resp.Mmr)
	}
	if resp.WinStreak != 3 {
		t.Errorf("expected win streak 3, got %d", resp.WinStreak)
	}
}

func TestGetRating_MissingPlayerID(t *testing.T) {
	h := New(newMockStore())
	_, err := h.GetRating(context.Background(), &ratingv1.GetRatingRequest{GameId: "tictactoe"})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

func TestGetRating_MissingGameID(t *testing.T) {
	h := New(newMockStore())
	_, err := h.GetRating(context.Background(), &ratingv1.GetRatingRequest{PlayerId: uuid.NewString()})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

func TestGetRating_InvalidPlayerID(t *testing.T) {
	h := New(newMockStore())
	_, err := h.GetRating(context.Background(), &ratingv1.GetRatingRequest{PlayerId: "bad", GameId: "tictactoe"})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}
