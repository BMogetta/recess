package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

// matchesStore serves fixed match history, which the shared fake leaves
// empty.
type matchesStore struct {
	*fakeStore
	matches []store.MatchHistoryEntry
}

func (m matchesStore) ListPlayerMatches(context.Context, uuid.UUID, int, int) ([]store.MatchHistoryEntry, error) {
	return m.matches, nil
}

func (m matchesStore) CountPlayerMatches(context.Context, uuid.UUID) (int, error) {
	return len(m.matches), nil
}

// Every game-server response with a schema is validated against it, from
// the real handlers, so a drift fails here instead of as a SchemaError in
// the UI.
func TestResponses_MatchSchemas(t *testing.T) {
	s := newFakeStore()
	owner, _ := s.CreatePlayer(context.Background(), "alice")
	guest, _ := s.CreatePlayer(context.Background(), "bob")
	durations, opponentName, isBot, profile := 93, "bob", true, "easy"
	st := matchesStore{fakeStore: s, matches: []store.MatchHistoryEntry{
		{ID: uuid.New(), SessionID: uuid.New(), GameID: "tictactoe", Outcome: store.OutcomeWin, EndedBy: store.EndedByNormal,
			DurationSecs: &durations, CreatedAt: time.Now().UTC(), OpponentID: &guest.ID, OpponentUsername: &opponentName},
		{ID: uuid.New(), SessionID: uuid.New(), GameID: "tictactoe", Outcome: store.OutcomeDraw, EndedBy: store.EndedByDraw,
			CreatedAt: time.Now().UTC(), OpponentID: &guest.ID, OpponentIsBot: &isBot, OpponentBotProfile: &profile},
	}}
	rate := 0.5
	s.GameStats = map[uuid.UUID][]store.PlayerGameStats{
		owner.ID: {{GameID: "tictactoe", GamesPlayed: 2, Wins: 1, Draws: 1, WinRate: &rate, CurrentStreak: 1, BestStreak: 1}},
	}
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	friendLookup := lobby.WithFriends(func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		return lobby.ActivityFriends{FriendIDs: []uuid.UUID{guest.ID}}, nil
	})
	router := api.NewRouter(lobby.New(s, reg, friendLookup), runtime.New(s, reg, nil, nil, nil), st, nil, nil, nil, nil, nil, nil)

	// A room with a bot, for add_bot.
	botRoom := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	testutil.CheckResponseSchema(t, "create_room.response", botRoom)
	var botView lobby.RoomView
	if err := json.Unmarshal(botRoom.Body.Bytes(), &botView); err != nil {
		t.Fatal(err)
	}
	testutil.CheckResponseSchema(t, "add_bot.response",
		postJSONAs(t, router, "/api/v1/rooms/"+botView.Room.ID.String()+"/bots", owner.ID, "player", map[string]string{"profile": "easy"}))
	_ = postJSONAs(t, router, "/api/v1/rooms/"+botView.Room.ID.String()+"/leave", owner.ID, "player", map[string]string{})

	// A room two players join and play in.
	created := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "chess"})
	testutil.CheckResponseSchema(t, "create_room.response", created)
	var view lobby.RoomView
	if err := json.Unmarshal(created.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	roomID := view.Room.ID.String()
	testutil.CheckResponseSchema(t, "join_room.response",
		postJSONAs(t, router, "/api/v1/rooms/join", guest.ID, "player", map[string]string{"code": view.Room.Code}))
	testutil.CheckResponseSchema(t, "get_room.response", getJSON(t, router, "/api/v1/rooms/"+roomID, owner.ID))
	checkRoomList(t, getJSON(t, router, "/api/v1/rooms?limit=10&offset=0", owner.ID))

	started := postJSONAs(t, router, "/api/v1/rooms/"+roomID+"/start", owner.ID, "player", map[string]string{})
	requireStatus(t, started, http.StatusOK, "start game")
	var session struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(started.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	for _, p := range []uuid.UUID{owner.ID, guest.ID} {
		requireStatus(t, postJSONAs(t, router, "/api/v1/sessions/"+session.ID+"/ready", p, "player", map[string]any{}), http.StatusOK, "ready")
	}
	got := getJSON(t, router, "/api/v1/sessions/"+session.ID, owner.ID)
	testutil.CheckResponseSchema(t, "get_session.response", got)
	var live struct {
		State struct {
			CurrentPlayerID uuid.UUID `json:"current_player_id"`
		} `json:"state"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &live); err != nil {
		t.Fatal(err)
	}
	testutil.CheckResponseSchema(t, "apply_move.response",
		postJSONAs(t, router, "/api/v1/sessions/"+session.ID+"/move", live.State.CurrentPlayerID, "player", map[string]any{"payload": map[string]any{"cell": 0}}))
	testutil.CheckResponseSchema(t, "send_reaction.response",
		postJSONAs(t, router, "/api/v1/sessions/"+session.ID+"/reactions", owner.ID, "player", map[string]string{"reaction": "good_game"}))
	testutil.CheckResponseSchema(t, "list_friend_games.response",
		getJSON(t, router, "/api/v1/players/"+owner.ID.String()+"/friend-games", owner.ID))
	testutil.CheckResponseSchema(t, "get_admin_stats.response",
		getJSONWithRole(t, router, "/api/v1/admin/stats", owner.ID, "manager"))

	// A finished casual session takes a rematch vote.
	rematchOwner, _, finished := rematchRoom(t, s, "REMATCH", store.RoomStatusFinished)
	testutil.CheckResponseSchema(t, "vote_rematch.response",
		postJSONAs(t, router, "/api/v1/sessions/"+finished.ID.String()+"/rematch", rematchOwner.ID, "player", map[string]string{}))

	playerPath := "/api/v1/players/" + owner.ID.String()
	testutil.CheckResponseSchema(t, "get_player_stats.response", getJSON(t, router, playerPath+"/stats", owner.ID))
	testutil.CheckResponseSchema(t, "list_player_game_stats.response", getJSON(t, router, playerPath+"/stats/games", owner.ID))
	testutil.CheckResponseSchema(t, "list_player_matches.response", getJSON(t, router, playerPath+"/matches", owner.ID))

	// Empty lists still match: a nil slice would serialize as null.
	stranger := "/api/v1/players/" + uuid.NewString()
	testutil.CheckResponseSchema(t, "list_player_game_stats.response", getJSON(t, router, stranger+"/stats/games", owner.ID))
	testutil.CheckResponseSchema(t, "list_friend_games.response",
		getJSON(t, router, "/api/v1/players/"+guest.ID.String()+"/friend-games", guest.ID))
}

// checkRoomList validates GET /rooms the way the frontend does: each item is
// a room view (get_room.response). list_rooms.response describes items as
// bare rooms, which the handler has never returned, so the frontend does not
// use it and shared/schemas lists it as a known mismatch.
func checkRoomList(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	requireStatus(t, rec, http.StatusOK, "list rooms")
	var page struct {
		Items []json.RawMessage `json:"items"`
		Total *int              `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || page.Total == nil || len(page.Items) == 0 {
		t.Fatalf("list rooms: want items and total, got %s", rec.Body.String())
	}
	for _, item := range page.Items {
		itemRec := httptest.NewRecorder()
		_, _ = itemRec.Write(item)
		testutil.CheckResponseSchema(t, "get_room.response", itemRec)
	}
}
