package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
	sharedmw "github.com/recess/shared/middleware"
)

type gameStatsResponse struct {
	PlayerID uuid.UUID               `json:"player_id"`
	Games    []store.PlayerGameStats `json:"games"`
}

// Stats are public: any authenticated caller reads any player's, and gets
// exactly that player's rows.
func TestListPlayerGameStats_PublicPerPlayer(t *testing.T) {
	router, s := newTestRouter(t)
	target, other, viewer := uuid.New(), uuid.New(), uuid.New()
	rate := 0.5
	s.GameStats = map[uuid.UUID][]store.PlayerGameStats{
		target: {{GameID: "tictactoe", GamesPlayed: 4, Wins: 2, Losses: 2, WinRate: &rate, CurrentStreak: 1, BestStreak: 2}},
		other:  {{GameID: "rootaccess", GamesPlayed: 9}},
	}

	w := getJSON(t, router, "/api/v1/players/"+target.String()+"/stats/games", viewer)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var got gameStatsResponse
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.PlayerID != target || len(got.Games) != 1 || got.Games[0].GameID != "tictactoe" || got.Games[0].BestStreak != 2 {
		t.Fatalf("unexpected response: %+v", got)
	}
}

func TestListPlayerGameStats_EmptyIsArray(t *testing.T) {
	router, _ := newTestRouter(t)
	w := getJSON(t, router, "/api/v1/players/"+uuid.NewString()+"/stats/games")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(w.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["games"]) != "[]" {
		t.Fatalf("games = %s, want []", raw["games"])
	}
}

func TestListPlayerGameStats_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)
	w := getJSON(t, router, "/api/v1/players/not-a-uuid/stats/games")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

// The response matches list_player_game_stats.response.json.
func TestListPlayerGameStats_MatchesSchema(t *testing.T) {
	router, s := newTestRouter(t)
	target := uuid.New()
	rate := 0.75
	s.GameStats = map[uuid.UUID][]store.PlayerGameStats{
		target: {
			{GameID: "tictactoe", GamesPlayed: 8, Wins: 6, Losses: 1, Draws: 1, WinRate: &rate, CurrentStreak: 3, BestStreak: 3},
			{GameID: "containmentprotocol", GamesPlayed: 1, Cooperative: 1},
		},
	}
	w := getJSON(t, router, "/api/v1/players/"+target.String()+"/stats/games")
	reg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// The registry validates bodies through its middleware, so the response
	// is replayed as a request body: 400 means it breaks the schema.
	check := reg.ValidateBody("list_player_game_stats.response")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	check.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(w.Body.Bytes())))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("response does not match its schema: %s\n%s", rec.Body.String(), w.Body.String())
	}
}
