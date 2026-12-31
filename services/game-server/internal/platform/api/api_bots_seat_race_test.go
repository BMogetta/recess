package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
)

// txFakeStore gives WithTx real rollback for bot rows: a bot player created
// through the transaction's Store is kept only when fn returns nil. Writes
// made on the outer store, outside WithTx, are not undone, as in Postgres.
// The commit writes the fake's map directly: single-goroutine tests only.
type txFakeStore struct {
	*fakeStore
	// staleCapacity makes the handler's early capacity read see an empty
	// room, as when a join lands between that read and the seat insert.
	staleCapacity bool
}

func (s *txFakeStore) ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]store.RoomPlayer, error) {
	if s.staleCapacity {
		return nil, nil
	}
	return s.fakeStore.ListRoomPlayers(ctx, roomID)
}

func (s *txFakeStore) WithTx(_ context.Context, fn func(store.Store) error) error {
	tx := &pendingBotStore{fakeStore: s.fakeStore}
	if err := fn(tx); err != nil {
		return err
	}
	for _, p := range tx.bots {
		s.Players[p.ID] = p
	}
	return nil
}

// pendingBotStore holds the bot rows created in a transaction until commit.
// Every other call goes to the fake store directly.
type pendingBotStore struct {
	*fakeStore
	bots []store.Player
}

func (s *pendingBotStore) CreateBotPlayer(_ context.Context, username, profile string) (store.Player, error) {
	p := store.Player{ID: uuid.New(), Username: username, IsBot: true, CreatedAt: time.Now()}
	if profile != "" {
		p.BotProfile = &profile
	}
	s.bots = append(s.bots, p)
	return p, nil
}

// A join that fills the room between add-bot's capacity read and its seat
// insert makes the seat insert fail. The bot player row must not outlive it
// (#459).
func TestAddBot_LostSeatRaceLeavesNoBotRow(t *testing.T) {
	s := &txFakeStore{fakeStore: newFakeStore()}
	reg := newFakeRegistry(&stubGame{}, &stubTicTacToeGame{})
	router := api.NewRouter(lobby.New(s, reg), runtime.New(s, reg, nil, nil, nil), s, nil, nil, nil, nil, nil, nil, nil, nil)
	ctx := context.Background()
	owner, _ := s.CreatePlayer(ctx, "alice")
	guest, _ := s.CreatePlayer(ctx, "bob")

	createResp := postJSONAs(t, router, "/api/v1/rooms", owner.ID, "player", map[string]string{"game_id": "tictactoe"})
	requireStatus(t, createResp, http.StatusCreated, "create room")
	var view struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&view)
	roomID := uuid.MustParse(view.Room.ID)
	if _, err := s.AddPlayerToRoomNextSeat(ctx, roomID, guest.ID); err != nil {
		t.Fatalf("seat guest: %v", err)
	}
	s.staleCapacity = true

	w := postJSONAs(t, router, "/api/v1/rooms/"+view.Room.ID+"/bots", owner.ID, "player", map[string]string{"profile": "easy"})
	requireStatus(t, w, http.StatusConflict, "add bot to a room filled after the capacity read")

	for _, p := range s.Players {
		if p.IsBot {
			t.Errorf("orphan bot player row left behind: %s", p.Username)
		}
	}
}
