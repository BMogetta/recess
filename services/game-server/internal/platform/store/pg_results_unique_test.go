package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/testutil"
)

func competitiveResult(sessionID uuid.UUID, winner, loser store.Player) store.CreateGameResultParams {
	return store.CreateGameResultParams{
		SessionID: sessionID,
		GameID:    "tictactoe",
		WinnerID:  &winner.ID,
		EndedBy:   store.EndedByNormal,
		Players: []store.GameResultPlayer{
			{PlayerID: winner.ID, Seat: 0, Outcome: store.OutcomeWin},
			{PlayerID: loser.ID, Seat: 1, Outcome: store.OutcomeLoss},
		},
	}
}

// A session has one result: a second one is refused as ErrSessionFinished,
// which every finish path already reads as "another path finished first",
// and the first result stays.
func TestCreateGameResult_SecondResultForSessionIsRefused(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, guest, room := setupRoom(t, s)
	session := createSession(t, s, room.ID)

	first, err := s.CreateGameResult(ctx, competitiveResult(session.ID, owner, guest))
	if err != nil {
		t.Fatalf("first CreateGameResult: %v", err)
	}
	_, err = s.CreateGameResult(ctx, competitiveResult(session.ID, guest, owner))
	if !errors.Is(err, store.ErrSessionFinished) {
		t.Fatalf("second CreateGameResult err = %v, want ErrSessionFinished", err)
	}

	got, err := s.GetGameResult(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetGameResult: %v", err)
	}
	if got.ID != first.ID || got.WinnerID == nil || *got.WinnerID != owner.ID {
		t.Fatalf("result = %+v, want the first one (winner %s)", got, owner.ID)
	}
	stats, err := s.GetPlayerStats(ctx, guest.ID)
	if err != nil {
		t.Fatalf("GetPlayerStats: %v", err)
	}
	if stats.TotalGames != 1 || stats.Wins != 0 {
		t.Fatalf("guest stats = %+v, want one game, no win", stats)
	}
}

// Inside a finish transaction the refused result surfaces as
// ErrSessionFinished and the transaction's other writes roll back.
func TestCreateGameResult_ConflictInTransactionRollsBack(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	owner, guest, room := setupRoom(t, s)
	session := createSession(t, s, room.ID)
	if _, err := s.CreateGameResult(ctx, competitiveResult(session.ID, owner, guest)); err != nil {
		t.Fatalf("first CreateGameResult: %v", err)
	}

	err := s.WithTx(ctx, func(tx store.Store) error {
		if err := tx.UpdateRoomStatus(ctx, room.ID, store.RoomStatusFinished); err != nil {
			return err
		}
		_, err := tx.CreateGameResult(ctx, competitiveResult(session.ID, guest, owner))
		return err
	})
	if !errors.Is(err, store.ErrSessionFinished) {
		t.Fatalf("WithTx err = %v, want ErrSessionFinished", err)
	}
	got, err := s.GetRoom(ctx, room.ID)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if got.Status == store.RoomStatusFinished {
		t.Error("room status write survived the rolled back transaction")
	}
}

// Migration 022 keeps the earliest result of a session, moves rating
// history to it and drops the rest, then adds the constraint.
func TestMigrationResultsUnique_DedupesExistingResults(t *testing.T) {
	ctx := context.Background()
	if storeMigrations[len(storeMigrations)-1] != testutil.MigrationResultsUnique {
		t.Fatal("storeMigrations must end with MigrationResultsUnique")
	}
	// The store schema without 022, plus 008 so rating_history has its
	// production shape (session_id, UNIQUE (session_id, player_id)).
	var before []testutil.Migration
	for _, m := range storeMigrations[:len(storeMigrations)-1] {
		before = append(before, m)
		if m == testutil.MigrationRating {
			before = append(before, testutil.MigrationRatingHistoryUnique)
		}
	}
	before = append(before, testutil.MigrationSoloSessions, testutil.MigrationResultsLoser)
	dsn := testutil.NewTestDB(t, before...)
	s, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	owner, guest, room := setupRoom(t, s)
	session := createSession(t, s, room.ID)
	other := createSession(t, s, room.ID)
	// insertResult writes a result row with its players directly, as the
	// store did before the constraint existed.
	insertResult := func(sessionID uuid.UUID, offsetSecs int) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := pool.QueryRow(ctx,
			`INSERT INTO game_results (session_id, game_id, winner_id, ended_by, created_at)
			 VALUES ($1, 'tictactoe', $2, 'win', NOW() + make_interval(secs => $3)) RETURNING id`,
			sessionID, owner.ID, offsetSecs).Scan(&id); err != nil {
			t.Fatalf("insert result: %v", err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO game_result_players (result_id, player_id, seat, outcome)
			 VALUES ($1, $2, 0, 'win'), ($1, $3, 1, 'loss')`, id, owner.ID, guest.ID); err != nil {
			t.Fatalf("insert result players: %v", err)
		}
		return id
	}
	// Inserted out of creation order, so the earliest is not the first row.
	ids := []uuid.UUID{insertResult(session.ID, 0), insertResult(session.ID, 1), insertResult(session.ID, 2)}
	kept := insertResult(session.ID, -5)
	single := insertResult(other.ID, 0)
	// Each player's history row points at a different duplicate, so moving
	// both to the kept result must not collide on (session_id, player_id).
	if _, err := pool.Exec(ctx,
		`INSERT INTO ratings.rating_history (player_id, game_id, result_id, session_id, mmr_before, mmr_after, delta)
		 VALUES ($1, 'tictactoe', $2, $5, 1000, 1016, 16),
		        ($3, 'tictactoe', $4, $5, 1000, 984, -16),
		        ($3, 'tictactoe', $6, $7, 984, 1000, 16)`,
		owner.ID, ids[2], guest.ID, ids[1], session.ID, single, other.ID); err != nil {
		t.Fatal(err)
	}

	_, file, _, _ := runtime.Caller(0)
	sql, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..",
		"shared", "db", "migrations", string(testutil.MigrationResultsUnique)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	var results []uuid.UUID
	rows, err := pool.Query(ctx, `SELECT id FROM game_results WHERE session_id = $1`, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		results = append(results, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0] != kept {
		t.Fatalf("results for the session = %v, want only the earliest %s", results, kept)
	}

	for _, p := range []store.Player{owner, guest} {
		var historyResult uuid.UUID
		if err := pool.QueryRow(ctx,
			`SELECT result_id FROM ratings.rating_history WHERE player_id = $1 AND session_id = $2`,
			p.ID, session.ID).Scan(&historyResult); err != nil {
			t.Fatal(err)
		}
		if historyResult != kept {
			t.Errorf("%s's rating history points at %s, want the kept result %s", p.Username, historyResult, kept)
		}
	}
	var otherHistory uuid.UUID
	if err := pool.QueryRow(ctx,
		`SELECT result_id FROM ratings.rating_history WHERE session_id = $1`, other.ID).Scan(&otherHistory); err != nil {
		t.Fatal(err)
	}
	if otherHistory != single {
		t.Errorf("untouched session's rating history points at %s, want %s", otherHistory, single)
	}
	var players int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM game_result_players WHERE result_id = ANY($1)`, ids).Scan(&players); err != nil {
		t.Fatal(err)
	}
	if players != 0 {
		t.Errorf("%d game_result_players rows left on deleted results", players)
	}
	if got, err := s.GetGameResult(ctx, other.ID); err != nil || got.ID != single {
		t.Errorf("untouched session result = %+v, %v; want %s", got, err, single)
	}

	if _, err := pool.Exec(ctx,
		`INSERT INTO game_results (session_id, game_id, ended_by) VALUES ($1, 'tictactoe', 'win')`, session.ID); err == nil {
		t.Error("a second result for the session was accepted after the migration")
	}
}
