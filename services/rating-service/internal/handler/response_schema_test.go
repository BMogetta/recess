package handler

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/testutil"
)

// Every rating-service response with a schema is validated against it, from
// the real handlers, with and without rows and avatars.
func TestResponses_MatchSchemas(t *testing.T) {
	st := newMockStore()
	rated, unrated := uuid.New(), uuid.New()
	profile := "hard"
	st.ratings[st.key(rated, "tictactoe")] = &store.PlayerRating{
		PlayerID: rated, GameID: "tictactoe", MMR: 1610, DisplayRating: 1580,
		GamesPlayed: 12, Wins: 7, Losses: 4, Draws: 1, WinStreak: 2, UpdatedAt: time.Now().UTC(),
	}
	st.leaderboard = []*store.LeaderboardRow{
		{PlayerRating: *st.ratings[st.key(rated, "tictactoe")], Username: "alice"},
		{PlayerRating: store.PlayerRating{PlayerID: uuid.New(), GameID: "tictactoe", DisplayRating: 1700, GamesPlayed: 30, UpdatedAt: time.Now().UTC()},
			Username: "bot:hard:1", IsBot: true, BotProfile: &profile},
	}
	st.history = map[string][]store.MMRPoint{
		st.key(rated, "tictactoe"): {{SessionID: uuid.New(), CreatedAt: time.Now().UTC(), MMRAfter: 1530}},
	}

	for _, avatars := range []AvatarSource{nil, &fakeAvatarSource{}} {
		r := chi.NewRouter()
		New(st, slog.Default(), avatars).RegisterRoutes(r)
		get := func(path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			return rec
		}
		testutil.CheckResponseSchema(t, "get_leaderboard.response", get("/api/v1/ratings/tictactoe/leaderboard?include_bots=true"))
		testutil.CheckResponseSchema(t, "get_leaderboard.response", get("/api/v1/ratings/rootaccess/leaderboard"))
		testutil.CheckResponseSchema(t, "get_player_rating.response", get("/api/v1/players/"+rated.String()+"/ratings/tictactoe"))
		testutil.CheckResponseSchema(t, "get_player_rating.response", get("/api/v1/players/"+unrated.String()+"/ratings/tictactoe"))
		testutil.CheckResponseSchema(t, "get_rating_history.response", get("/api/v1/players/"+rated.String()+"/ratings/tictactoe/history"))
		testutil.CheckResponseSchema(t, "get_rating_history.response", get("/api/v1/players/"+unrated.String()+"/ratings/tictactoe/history"))
	}
}
