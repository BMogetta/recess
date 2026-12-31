package testutil

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/platform/store"
)

// The fake lists the same sessions as PGStore.ListSessionsWithBots: casual,
// active, not suspended, with a bot on the move or a bot seated.
func TestFakeStore_ListSessionsWithBots(t *testing.T) {
	ctx := context.Background()
	f := NewFakeStore()
	human, _ := f.CreatePlayer(ctx, "h")
	b, _ := f.CreateBotPlayer(ctx, "bot:easy:x", "easy")
	room, _ := f.CreateRoom(ctx, store.CreateRoomParams{Code: "r1", GameID: "g", OwnerID: human.ID, MaxPlayers: 2})
	_ = f.AddPlayerToRoom(ctx, room.ID, human.ID, 0)
	botRoom, _ := f.CreateRoom(ctx, store.CreateRoomParams{Code: "r2", GameID: "g", OwnerID: human.ID, MaxPlayers: 2})
	_ = f.AddPlayerToRoom(ctx, botRoom.ID, b.ID, 0)

	newSession := func(roomID uuid.UUID, current string, mode store.SessionMode) store.GameSession {
		t.Helper()
		gs, err := f.CreateGameSession(ctx, roomID, "g", []byte(`{"current_player_id":"`+current+`","data":{}}`), nil, mode)
		if err != nil {
			t.Fatal(err)
		}
		return gs
	}
	botTurn := newSession(room.ID, b.ID.String(), store.SessionModeCasual)
	newSession(room.ID, human.ID.String(), store.SessionModeCasual)
	newSession(room.ID, "", store.SessionModeCasual)
	newSession(room.ID, b.ID.String(), store.SessionModeRanked)
	suspended := newSession(room.ID, b.ID.String(), store.SessionModeCasual)
	_ = f.SuspendSession(ctx, suspended.ID, "test")
	inPhase := newSession(botRoom.ID, "", store.SessionModeCasual)
	newSession(botRoom.ID, "", store.SessionModeRanked)

	sessions, err := f.ListSessionsWithBots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]bool{}
	for _, gs := range sessions {
		got[gs.ID] = true
	}
	if len(sessions) != 2 || !got[botTurn.ID] || !got[inPhase.ID] {
		t.Fatalf("got %v, want the bot-turn session %s and the session seating a bot %s", got, botTurn.ID, inPhase.ID)
	}
}
