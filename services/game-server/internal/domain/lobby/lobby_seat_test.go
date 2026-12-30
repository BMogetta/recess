package lobby_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

// After a leave, the next join must take the free seat instead of reusing
// seat = len(players), which is still occupied.
func TestJoinRoom_AfterLeave_TakesFreeSeat(t *testing.T) {
	s := newFakeStore()
	svc := lobby.New(s, newFakeRegistry(&stubGame{id: "party", minPlayers: 2, maxPlayers: 3}))
	ctx := context.Background()
	owner := createPlayer(t, s, "alice")
	bob := createPlayer(t, s, "bob")
	carol := createPlayer(t, s, "carol")
	dave := createPlayer(t, s, "dave")

	view, err := svc.CreateRoom(ctx, "party", owner.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []uuid.UUID{bob.ID, carol.ID} {
		if _, err := svc.JoinRoom(ctx, view.Room.Code, p); err != nil {
			t.Fatal(err)
		}
	}
	// bob held seat 1.
	if _, err := svc.LeaveRoom(ctx, view.Room.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	joined, err := svc.JoinRoom(ctx, view.Room.Code, dave.ID)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	seats := map[int]uuid.UUID{}
	for _, p := range joined.Players {
		if other, dup := seats[p.Seat]; dup {
			t.Fatalf("seat %d shared by %s and %s", p.Seat, other, p.ID)
		}
		seats[p.Seat] = p.ID
	}
	if seats[1] != dave.ID {
		t.Errorf("dave should take the freed seat 1, seats = %v", seats)
	}
}

// Many players join a room concurrently against real Postgres: the room
// must never exceed max_players and no two players may share a seat.
func TestJoinRoom_Concurrent_RespectsCapacityAndSeats(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	dsn := testutil.NewTestDB(t,
		testutil.MigrationInitial,
		testutil.MigrationUserService,
		testutil.MigrationRating,
		testutil.MigrationBotProfile,
		testutil.MigrationCoopResults,
		testutil.Migration("012_room_players_unique_seat.up.sql"),
	)
	ctx := context.Background()
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)

	const maxPlayers = 4
	svc := lobby.New(st, newFakeRegistry(&stubGame{id: "party", minPlayers: 2, maxPlayers: maxPlayers}))

	owner, err := st.CreatePlayer(ctx, "owner")
	if err != nil {
		t.Fatal(err)
	}
	view, err := svc.CreateRoom(ctx, "party", owner.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	const joiners = 12
	ids := make([]uuid.UUID, joiners)
	for i := range ids {
		p, err := st.CreatePlayer(ctx, fmt.Sprintf("joiner-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = p.ID
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	joined, full := 0, 0
	var unexpected []error
	for _, id := range ids {
		wg.Add(1)
		go func(id uuid.UUID) {
			defer wg.Done()
			<-start
			_, err := svc.JoinRoom(ctx, view.Room.Code, id)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				joined++
			case errors.Is(err, lobby.ErrRoomFull):
				full++
			default:
				unexpected = append(unexpected, err)
			}
		}(id)
	}
	close(start)
	wg.Wait()

	for _, err := range unexpected {
		t.Errorf("unexpected join error: %v", err)
	}
	if joined != maxPlayers-1 {
		t.Errorf("joined = %d, want %d (room capacity %d incl. owner)", joined, maxPlayers-1, maxPlayers)
	}
	if full != joiners-(maxPlayers-1) {
		t.Errorf("ErrRoomFull = %d, want %d", full, joiners-(maxPlayers-1))
	}

	players, err := st.ListRoomPlayers(ctx, view.Room.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(players) > maxPlayers {
		t.Errorf("room holds %d players, max %d", len(players), maxPlayers)
	}
	seen := map[int]bool{}
	for _, p := range players {
		if seen[p.Seat] {
			t.Errorf("seat %d assigned twice", p.Seat)
		}
		seen[p.Seat] = true
	}
}
