package store_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/testutil"
)

type testEnv struct {
	store store.Store
	pool  *pgxpool.Pool
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	dsn := testutil.NewTestDB(t,
		testutil.MigrationInitial,
		testutil.MigrationRating,
		testutil.MigrationBotProfile,
		testutil.Migration("008_rating_history_unique.up.sql"),
		testutil.Migration("015_rating_win_loss_draw.up.sql"),
	)

	s, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("failed to connect pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return testEnv{store: s, pool: pool}
}

func (e testEnv) seedPlayer(t *testing.T, username string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO players (id, username) VALUES ($1, $2)`, id, username)
	if err != nil {
		t.Fatalf("seedPlayer: %v", err)
	}
	return id
}

// seedGameResult creates the full FK chain (room → session → result) and
// returns (sessionID, resultID).
func (e testEnv) seedGameResult(t *testing.T, ownerID uuid.UUID, gameID string) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()

	roomID := uuid.New()
	code := uuid.New().String()[:8]
	_, err := e.pool.Exec(ctx,
		`INSERT INTO rooms (id, code, game_id, owner_id, max_players) VALUES ($1, $2, $3, $4, 2)`,
		roomID, code, gameID, ownerID)
	if err != nil {
		t.Fatalf("seedRoom: %v", err)
	}

	sessionID := uuid.New()
	_, err = e.pool.Exec(ctx,
		`INSERT INTO game_sessions (id, room_id, game_id, state) VALUES ($1, $2, $3, '{}')`,
		sessionID, roomID, gameID)
	if err != nil {
		t.Fatalf("seedSession: %v", err)
	}

	resultID := uuid.New()
	_, err = e.pool.Exec(ctx,
		`INSERT INTO game_results (id, session_id, game_id, winner_id, ended_by) VALUES ($1, $2, $3, $4, 'win')`,
		resultID, sessionID, gameID, ownerID)
	if err != nil {
		t.Fatalf("seedResult: %v", err)
	}

	return sessionID, resultID
}

func TestGetRatingDefault(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	playerID := env.seedPlayer(t, "alice")

	r, err := env.store.GetRating(ctx, playerID, "tictactoe")
	if err != nil {
		t.Fatalf("GetRating: %v", err)
	}
	if r.MMR != 1500 {
		t.Errorf("expected default MMR 1500, got %f", r.MMR)
	}
	if r.GamesPlayed != 0 {
		t.Errorf("expected 0 games, got %d", r.GamesPlayed)
	}
}

func TestGetRatingsDefaultBatch(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")
	p2 := env.seedPlayer(t, "bob")

	ratings, err := env.store.GetRatings(ctx, []uuid.UUID{p1, p2}, "tictactoe")
	if err != nil {
		t.Fatalf("GetRatings: %v", err)
	}
	if len(ratings) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(ratings))
	}
	for _, id := range []uuid.UUID{p1, p2} {
		if ratings[id].MMR != 1500 {
			t.Errorf("player %s: expected MMR 1500, got %f", id, ratings[id].MMR)
		}
	}
}

func TestGetRatingsEmpty(t *testing.T) {
	env := newTestEnv(t)
	ratings, err := env.store.GetRatings(context.Background(), nil, "tictactoe")
	if err != nil {
		t.Fatalf("GetRatings: %v", err)
	}
	if len(ratings) != 0 {
		t.Errorf("expected empty map, got %d", len(ratings))
	}
}

func TestUpsertAndGetRating(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")

	err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1550, DisplayRating: 1540, GamesPlayed: 5, WinStreak: 3},
	}, nil)
	if err != nil {
		t.Fatalf("UpsertRatings: %v", err)
	}

	r, _ := env.store.GetRating(ctx, p1, "tictactoe")
	if r.MMR != 1550 {
		t.Errorf("expected MMR 1550, got %f", r.MMR)
	}
	if r.GamesPlayed != 5 {
		t.Errorf("expected 5 games, got %d", r.GamesPlayed)
	}
	if r.WinStreak != 3 {
		t.Errorf("expected win streak 3, got %d", r.WinStreak)
	}
}

// Wins, losses and draws round-trip through the upsert, the single and batch
// reads, the leaderboard, and the locked read ApplyRatings hands to compute.
func TestWinLossDrawRoundTrip(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	p1 := env.seedPlayer(t, "alice")

	if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1550, DisplayRating: 1540, GamesPlayed: 9, Wins: 5, Losses: 3, Draws: 1},
	}, nil); err != nil {
		t.Fatalf("UpsertRatings: %v", err)
	}

	check := func(where string, r *store.PlayerRating) {
		t.Helper()
		if r.Wins != 5 || r.Losses != 3 || r.Draws != 1 {
			t.Errorf("%s: W/L/D = %d/%d/%d, want 5/3/1", where, r.Wins, r.Losses, r.Draws)
		}
	}
	r, err := env.store.GetRating(ctx, p1, "tictactoe")
	if err != nil {
		t.Fatal(err)
	}
	check("GetRating", r)
	batch, err := env.store.GetRatings(ctx, []uuid.UUID{p1}, "tictactoe")
	if err != nil {
		t.Fatal(err)
	}
	check("GetRatings", batch[p1])
	lb, err := env.store.GetLeaderboard(ctx, "tictactoe", 10, 0, 1, false)
	if err != nil || len(lb) != 1 {
		t.Fatalf("GetLeaderboard: %v (%d rows)", err, len(lb))
	}
	check("GetLeaderboard", &lb[0].PlayerRating)
	err = env.store.ApplyRatings(ctx, "tictactoe", []uuid.UUID{p1},
		func(cur map[uuid.UUID]*store.PlayerRating) ([]*store.PlayerRating, []store.HistoryEntry, error) {
			check("ApplyRatings", cur[p1])
			return nil, nil, nil
		})
	if err != nil {
		t.Fatalf("ApplyRatings: %v", err)
	}
}

func TestUpsertRatingsWithHistory(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")
	sessionID, resultID := env.seedGameResult(t, p1, "tictactoe")

	err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1520, DisplayRating: 1515, GamesPlayed: 1, WinStreak: 1},
	}, []store.HistoryEntry{
		{PlayerID: p1, GameID: "tictactoe", SessionID: sessionID, ResultID: resultID, MMRBefore: 1500, MMRAfter: 1520, Delta: 20},
	})
	if err != nil {
		t.Fatalf("UpsertRatings with history: %v", err)
	}

	// Verify history was inserted.
	var count int
	if err := env.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ratings.rating_history WHERE player_id = $1 AND game_id = $2`,
		p1, "tictactoe",
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected 1 history entry, got %d", count)
	}
}

func TestUpsertRatings_DuplicateSessionRejected(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")
	sessionID, resultID := env.seedGameResult(t, p1, "tictactoe")

	if err := env.store.UpsertRatings(ctx,
		[]*store.PlayerRating{
			{PlayerID: p1, GameID: "tictactoe", MMR: 1520, DisplayRating: 1515, GamesPlayed: 1, WinStreak: 1},
		},
		[]store.HistoryEntry{
			{PlayerID: p1, GameID: "tictactoe", SessionID: sessionID, ResultID: resultID, MMRBefore: 1500, MMRAfter: 1520, Delta: 20},
		},
	); err != nil {
		t.Fatalf("first UpsertRatings: %v", err)
	}

	// Same session delivered again — must be rejected with the sentinel so
	// the caller can treat it as an idempotent success and NOT re-apply the
	// rating delta.
	err := env.store.UpsertRatings(ctx,
		[]*store.PlayerRating{
			{PlayerID: p1, GameID: "tictactoe", MMR: 1600, DisplayRating: 1600, GamesPlayed: 99, WinStreak: 99},
		},
		[]store.HistoryEntry{
			{PlayerID: p1, GameID: "tictactoe", SessionID: sessionID, ResultID: resultID, MMRBefore: 1520, MMRAfter: 1600, Delta: 80},
		},
	)
	if !errors.Is(err, store.ErrSessionAlreadyProcessed) {
		t.Fatalf("expected ErrSessionAlreadyProcessed, got %v", err)
	}

	var count int
	if err := env.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ratings.rating_history WHERE session_id = $1 AND player_id = $2`,
		sessionID, p1,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected exactly 1 history row for (session, player), got %d", count)
	}

	// The rating row must still reflect the first call — the second call's
	// delta (mmr=1600, games_played=99) must never be applied.
	r, _ := env.store.GetRating(ctx, p1, "tictactoe")
	if r.MMR != 1520 {
		t.Errorf("expected MMR 1520 (no double-apply), got %f", r.MMR)
	}
	if r.GamesPlayed != 1 {
		t.Errorf("expected 1 game played (no double-apply), got %d", r.GamesPlayed)
	}
}

func TestUpsertOverwritesExisting(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")

	if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1500, DisplayRating: 1500, GamesPlayed: 1},
	}, nil); err != nil {
		t.Fatal(err)
	}

	if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1600, DisplayRating: 1580, GamesPlayed: 10, WinStreak: 5},
	}, nil); err != nil {
		t.Fatal(err)
	}

	r, _ := env.store.GetRating(ctx, p1, "tictactoe")
	if r.MMR != 1600 {
		t.Errorf("expected MMR 1600 after upsert, got %f", r.MMR)
	}
	if r.GamesPlayed != 10 {
		t.Errorf("expected 10 games after upsert, got %d", r.GamesPlayed)
	}
}

func TestLeaderboard(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")
	p2 := env.seedPlayer(t, "bob")
	p3 := env.seedPlayer(t, "carol")

	if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1600, DisplayRating: 1600, GamesPlayed: 10},
		{PlayerID: p2, GameID: "tictactoe", MMR: 1500, DisplayRating: 1500, GamesPlayed: 5},
		{PlayerID: p3, GameID: "tictactoe", MMR: 1550, DisplayRating: 1550, GamesPlayed: 2},
	}, nil); err != nil {
		t.Fatal(err)
	}

	// minGames=3 should exclude carol (2 games).
	lb, err := env.store.GetLeaderboard(ctx, "tictactoe", 10, 0, 3, false)
	if err != nil {
		t.Fatalf("GetLeaderboard: %v", err)
	}
	if len(lb) != 2 {
		t.Fatalf("expected 2 entries (carol excluded), got %d", len(lb))
	}
	if lb[0].PlayerID != p1 {
		t.Error("expected alice first (highest display_rating)")
	}
	if lb[0].Username == "" {
		t.Error("expected username populated from JOIN")
	}

	count, err := env.store.CountLeaderboard(ctx, "tictactoe", 3, false)
	if err != nil {
		t.Fatalf("CountLeaderboard: %v", err)
	}
	if count != 2 {
		t.Errorf("expected count 2, got %d", count)
	}
}

func TestLeaderboardExcludesBotsByDefault(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	human := env.seedPlayer(t, "alice")
	botID := uuid.New()
	if _, err := env.pool.Exec(ctx,
		`INSERT INTO players (id, username, is_bot, bot_profile) VALUES ($1, 'bot_easy_x', TRUE, 'easy')`,
		botID,
	); err != nil {
		t.Fatalf("seed bot: %v", err)
	}

	if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: human, GameID: "tictactoe", MMR: 1600, DisplayRating: 1600, GamesPlayed: 10},
		{PlayerID: botID, GameID: "tictactoe", MMR: 1800, DisplayRating: 1800, GamesPlayed: 50},
	}, nil); err != nil {
		t.Fatal(err)
	}

	// Default path (includeBots=false): bot filtered out even though its
	// rating is higher.
	human_only, err := env.store.GetLeaderboard(ctx, "tictactoe", 10, 0, 0, false)
	if err != nil {
		t.Fatalf("GetLeaderboard: %v", err)
	}
	if len(human_only) != 1 || human_only[0].PlayerID != human {
		t.Fatalf("default should hide bots; got %d rows", len(human_only))
	}

	// includeBots=true: both rows, bot first (higher rating) with profile set.
	all, err := env.store.GetLeaderboard(ctx, "tictactoe", 10, 0, 0, true)
	if err != nil {
		t.Fatalf("GetLeaderboard(include): %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("include_bots=true should return 2 rows, got %d", len(all))
	}
	if !all[0].IsBot || all[0].BotProfile == nil || *all[0].BotProfile != "easy" {
		t.Errorf("expected bot row first with profile=easy, got is_bot=%v profile=%v", all[0].IsBot, all[0].BotProfile)
	}

	// Count mirrors the filter.
	n, _ := env.store.CountLeaderboard(ctx, "tictactoe", 0, false)
	if n != 1 {
		t.Errorf("CountLeaderboard default: got %d, want 1", n)
	}
	n, _ = env.store.CountLeaderboard(ctx, "tictactoe", 0, true)
	if n != 2 {
		t.Errorf("CountLeaderboard include_bots: got %d, want 2", n)
	}
}

func TestLeaderboardPagination(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")
	p2 := env.seedPlayer(t, "bob")

	if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
		{PlayerID: p1, GameID: "tictactoe", MMR: 1600, DisplayRating: 1600, GamesPlayed: 10},
		{PlayerID: p2, GameID: "tictactoe", MMR: 1500, DisplayRating: 1500, GamesPlayed: 10},
	}, nil); err != nil {
		t.Fatal(err)
	}

	// Page 1: limit 1.
	page1, _ := env.store.GetLeaderboard(ctx, "tictactoe", 1, 0, 0, false)
	if len(page1) != 1 || page1[0].PlayerID != p1 {
		t.Error("page 1 should have alice")
	}

	// Page 2: offset 1.
	page2, _ := env.store.GetLeaderboard(ctx, "tictactoe", 1, 1, 0, false)
	if len(page2) != 1 || page2[0].PlayerID != p2 {
		t.Error("page 2 should have bob")
	}
}

// Players with the same display rating must come back in a fixed order,
// or paging with limit/offset can show one player twice and skip another.
// Ties break by player_id ascending.
func TestLeaderboardTiesHaveStableOrder(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	ids := make([]uuid.UUID, 5)
	for i := range ids {
		ids[i] = env.seedPlayer(t, fmt.Sprintf("tied%d", i))
	}
	// Insert in descending id order so the physical row order disagrees
	// with the expected tie order.
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(b[:], a[:]) })
	for _, id := range ids {
		if err := env.store.UpsertRatings(ctx, []*store.PlayerRating{
			{PlayerID: id, GameID: "tictactoe", MMR: 1500, DisplayRating: 1520, GamesPlayed: 10},
		}, nil); err != nil {
			t.Fatal(err)
		}
	}

	var paged []uuid.UUID
	for offset := 0; offset < len(ids); offset++ {
		page, err := env.store.GetLeaderboard(ctx, "tictactoe", 1, offset, 0, false)
		if err != nil {
			t.Fatalf("GetLeaderboard offset %d: %v", offset, err)
		}
		if len(page) != 1 {
			t.Fatalf("offset %d: got %d rows, want 1", offset, len(page))
		}
		paged = append(paged, page[0].PlayerID)
	}

	want := slices.Clone(ids)
	slices.SortFunc(want, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	if !slices.Equal(paged, want) {
		t.Errorf("paged tied rows out of order:\n got  %v\n want %v", paged, want)
	}

	full, err := env.store.GetLeaderboard(ctx, "tictactoe", len(ids), 0, 0, false)
	if err != nil {
		t.Fatalf("GetLeaderboard: %v", err)
	}
	got := make([]uuid.UUID, len(full))
	for i, row := range full {
		got[i] = row.PlayerID
	}
	if !slices.Equal(got, want) {
		t.Errorf("tied rows out of order:\n got  %v\n want %v", got, want)
	}
}

// A database failure must surface as an error, not as a brand-new player's
// default rating: callers (matchmaking, the public rating endpoint) would
// otherwise treat an outage as everyone being at 1500.
func TestGetRating_DBErrorIsNotMaskedAsDefault(t *testing.T) {
	env := newTestEnv(t)
	playerID := env.seedPlayer(t, "alice")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	r, err := env.store.GetRating(ctx, playerID, "tictactoe")
	if err == nil {
		t.Fatalf("expected an error from a failed query, got rating %+v", r)
	}
}

func TestApplyRatings_LocksDefaultsAndRejectsDuplicateSession(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	p1 := env.seedPlayer(t, "alice")
	sessionID, resultID := env.seedGameResult(t, p1, "tictactoe")

	compute := func(current map[uuid.UUID]*store.PlayerRating) ([]*store.PlayerRating, []store.HistoryEntry, error) {
		cur := current[p1]
		if cur == nil {
			t.Fatal("compute called without the requested player")
		}
		next := *cur
		next.MMR += 20
		next.GamesPlayed++
		return []*store.PlayerRating{&next}, []store.HistoryEntry{{
			PlayerID: p1, GameID: "tictactoe", SessionID: sessionID, ResultID: resultID,
			MMRBefore: cur.MMR, MMRAfter: next.MMR, Delta: 20,
		}}, nil
	}

	if err := env.store.ApplyRatings(ctx, "tictactoe", []uuid.UUID{p1}, compute); err != nil {
		t.Fatalf("ApplyRatings: %v", err)
	}
	r, _ := env.store.GetRating(ctx, p1, "tictactoe")
	if r.MMR != 1520 || r.GamesPlayed != 1 {
		t.Fatalf("after first apply: mmr=%v games=%d, want 1520/1", r.MMR, r.GamesPlayed)
	}

	err := env.store.ApplyRatings(ctx, "tictactoe", []uuid.UUID{p1}, compute)
	if !errors.Is(err, store.ErrSessionAlreadyProcessed) {
		t.Fatalf("second apply: want ErrSessionAlreadyProcessed, got %v", err)
	}
	r, _ = env.store.GetRating(ctx, p1, "tictactoe")
	if r.MMR != 1520 || r.GamesPlayed != 1 {
		t.Errorf("duplicate applied: mmr=%v games=%d", r.MMR, r.GamesPlayed)
	}
}

func TestApplyRatings_ComputeErrorLeavesNoDefaultRow(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	p1 := env.seedPlayer(t, "alice")

	boom := errors.New("boom")
	err := env.store.ApplyRatings(ctx, "tictactoe", []uuid.UUID{p1},
		func(map[uuid.UUID]*store.PlayerRating) ([]*store.PlayerRating, []store.HistoryEntry, error) {
			return nil, nil, boom
		})
	if !errors.Is(err, boom) {
		t.Fatalf("want compute error, got %v", err)
	}
	var n int
	if err := env.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM ratings.ratings WHERE player_id = $1`, p1).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("default rating row survived a rolled-back apply: %d rows", n)
	}
}
