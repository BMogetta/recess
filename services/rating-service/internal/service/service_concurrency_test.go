package service

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/events"
	"github.com/recess/shared/testutil"
)

// Several game.session.finished events for the same player processed at
// once (two replicas, or a redelivery overlapping the next match) must all
// count. With an unlocked read-modify-write each starts from the same base
// and the last write wins.
func TestProcessGameFinished_ConcurrentEventsForSamePlayer_NoLostUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	dsn := testutil.NewTestDB(t,
		testutil.MigrationInitial,
		testutil.MigrationRating,
		testutil.MigrationBotProfile,
		testutil.Migration("008_rating_history_unique.up.sql"),
		testutil.Migration("015_rating_win_loss_draw.up.sql"),
	)
	ctx := context.Background()
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	seedPlayer := func() uuid.UUID {
		id := uuid.New()
		if _, err := pool.Exec(ctx, `INSERT INTO players (id, username) VALUES ($1, $2)`,
			id, "p-"+id.String()[:8]); err != nil {
			t.Fatal(err)
		}
		return id
	}
	seedResult := func(owner uuid.UUID) (sessionID, resultID uuid.UUID) {
		roomID, sessionID, resultID := uuid.New(), uuid.New(), uuid.New()
		if _, err := pool.Exec(ctx,
			`INSERT INTO rooms (id, code, game_id, owner_id, max_players) VALUES ($1, $2, 'tictactoe', $3, 2)`,
			roomID, roomID.String()[:8], owner); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_sessions (id, room_id, game_id, state) VALUES ($1, $2, 'tictactoe', '{}')`,
			sessionID, roomID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_results (id, session_id, game_id, winner_id, ended_by) VALUES ($1, $2, 'tictactoe', $3, 'win')`,
			resultID, sessionID, owner); err != nil {
			t.Fatal(err)
		}
		return sessionID, resultID
	}

	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	hero := seedPlayer()

	const games = 12
	evts := make([]events.GameSessionFinished, games)
	for i := range evts {
		opp := seedPlayer()
		sessionID, resultID := seedResult(hero)
		evts[i] = events.GameSessionFinished{
			SessionID: sessionID.String(),
			ResultID:  resultID.String(),
			GameID:    "tictactoe",
			Mode:      "ranked",
			Players: []events.SessionPlayer{
				{PlayerID: hero.String(), Outcome: "win"},
				{PlayerID: opp.String(), Outcome: "loss"},
			},
		}
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, games)
	for _, evt := range evts {
		wg.Add(1)
		go func(evt events.GameSessionFinished) {
			defer wg.Done()
			<-start
			if err := svc.ProcessGameFinished(ctx, evt); err != nil {
				errs <- err
			}
		}(evt)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("ProcessGameFinished: %v", err)
	}

	r, err := st.GetRating(ctx, hero, "tictactoe")
	if err != nil {
		t.Fatal(err)
	}
	if r.GamesPlayed != games {
		t.Errorf("games_played = %d, want %d (updates were lost)", r.GamesPlayed, games)
	}
	if r.WinStreak != games {
		t.Errorf("win_streak = %d, want %d", r.WinStreak, games)
	}

	// History must chain: each row starts where the previous one ended.
	rows, err := pool.Query(ctx,
		`SELECT mmr_before, mmr_after FROM ratings.rating_history
		 WHERE player_id = $1 ORDER BY id`, hero)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	prev := rating.DefaultMMR
	n := 0
	for rows.Next() {
		var before, after float64
		if err := rows.Scan(&before, &after); err != nil {
			t.Fatal(err)
		}
		if before != prev {
			t.Errorf("history row %d: mmr_before = %v, want previous mmr_after %v", n, before, prev)
		}
		prev = after
		n++
	}
	if n != games {
		t.Errorf("history rows = %d, want %d", n, games)
	}
	if r.MMR != prev {
		t.Errorf("stored mmr = %v, want last history mmr_after %v", r.MMR, prev)
	}
}
