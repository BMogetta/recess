package service

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/events"
)

// --- mock store --------------------------------------------------------------

type mockStore struct {
	ratings      map[string]*store.PlayerRating // key: "playerID:gameID"
	upserts      []*store.PlayerRating
	history      []store.HistoryEntry
	seenSessions map[string]bool // key: "sessionID:playerID"
}

func (m *mockStore) Ping(context.Context) error { return nil }

func newMockStore() *mockStore {
	return &mockStore{ratings: make(map[string]*store.PlayerRating)}
}

func (m *mockStore) key(id uuid.UUID, gameID string) string {
	return id.String() + ":" + gameID
}

func (m *mockStore) GetRating(_ context.Context, playerID uuid.UUID, gameID string) (*store.PlayerRating, error) {
	if r, ok := m.ratings[m.key(playerID, gameID)]; ok {
		return r, nil
	}
	return &store.PlayerRating{
		PlayerID:      playerID,
		GameID:        gameID,
		MMR:           rating.DefaultMMR,
		DisplayRating: rating.DefaultMMR,
	}, nil
}

// ratingsFor reads the current ratings the way the Postgres store does
// inside ApplyRatings: missing rows come back with default values.
func (m *mockStore) ratingsFor(playerIDs []uuid.UUID, gameID string) map[uuid.UUID]*store.PlayerRating {
	result := make(map[uuid.UUID]*store.PlayerRating, len(playerIDs))
	for _, id := range playerIDs {
		if r, ok := m.ratings[m.key(id, gameID)]; ok {
			result[id] = r
		} else {
			result[id] = &store.PlayerRating{
				PlayerID:      id,
				GameID:        gameID,
				MMR:           rating.DefaultMMR,
				DisplayRating: rating.DefaultMMR,
			}
		}
	}
	return result
}

func (m *mockStore) GetLeaderboard(_ context.Context, _ string, _, _, _ int, _ bool) ([]*store.LeaderboardRow, error) {
	return nil, nil
}

func (m *mockStore) ListMMRHistory(context.Context, uuid.UUID, string) ([]store.MMRPoint, error) {
	return []store.MMRPoint{}, nil
}

func (m *mockStore) CountLeaderboard(_ context.Context, _ string, _ int, _ bool) (int, error) {
	return 0, nil
}

func (m *mockStore) UpsertRatings(_ context.Context, updates []*store.PlayerRating, history []store.HistoryEntry) error {
	// Enforce UNIQUE(session_id, player_id) the same way the real store does
	// so re-delivery tests exercise the dedupe path.
	// Duplicates inside one batch count too, like a second INSERT in the
	// same transaction. Nothing is kept on failure (the tx rolls back).
	if m.seenSessions == nil {
		m.seenSessions = make(map[string]bool)
	}
	batch := make(map[string]bool, len(history))
	for _, h := range history {
		sessionKey := h.SessionID.String() + ":" + h.PlayerID.String()
		if m.seenSessions[sessionKey] || batch[sessionKey] {
			return store.ErrSessionAlreadyProcessed
		}
		batch[sessionKey] = true
	}
	for k := range batch {
		m.seenSessions[k] = true
	}
	m.upserts = updates
	m.history = append(m.history, history...)
	for _, u := range updates {
		m.ratings[m.key(u.PlayerID, u.GameID)] = u
	}
	return nil
}

func (m *mockStore) ApplyRatings(ctx context.Context, gameID string, playerIDs []uuid.UUID, compute store.RatingUpdateFunc) error {
	current := m.ratingsFor(playerIDs, gameID)
	updates, history, err := compute(current)
	if err != nil {
		return err
	}
	return m.UpsertRatings(ctx, updates, history)
}

// --- tests -------------------------------------------------------------------

func TestProcessGameFinished_Ranked1v1(t *testing.T) {
	st := newMockStore()
	engine := rating.NewDefaultEngine()
	svc := New(st, engine, slog.Default())

	winner := uuid.New()
	loser := uuid.New()

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: winner.String(), Outcome: "win"},
			{PlayerID: loser.String(), Outcome: "loss"},
		},
	}

	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("ProcessGameFinished: %v", err)
	}

	if len(st.upserts) != 2 {
		t.Fatalf("expected 2 upserts, got %d", len(st.upserts))
	}
	if len(st.history) != 2 {
		t.Fatalf("expected 2 history entries, got %d", len(st.history))
	}

	var winnerRating, loserRating *store.PlayerRating
	for _, u := range st.upserts {
		if u.PlayerID == winner {
			winnerRating = u
		} else {
			loserRating = u
		}
	}

	if winnerRating.MMR <= rating.DefaultMMR {
		t.Errorf("winner MMR should increase from default, got %f", winnerRating.MMR)
	}
	if loserRating.MMR >= rating.DefaultMMR {
		t.Errorf("loser MMR should decrease from default, got %f", loserRating.MMR)
	}
	if winnerRating.GamesPlayed != 1 {
		t.Errorf("expected 1 game played, got %d", winnerRating.GamesPlayed)
	}
}

// Each rated session adds one win, loss or draw per player from the
// per-player outcome; a forfeit counts as a loss. The counts build on the
// stored ones.
func TestProcessGameFinished_CountsWinsLossesDraws(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	a, b := uuid.New(), uuid.New()

	play := func(outA, outB string) {
		t.Helper()
		evt := events.GameSessionFinished{
			SessionID: uuid.NewString(),
			ResultID:  uuid.NewString(),
			GameID:    "tictactoe",
			Mode:      "ranked",
			Players: []events.SessionPlayer{
				{PlayerID: a.String(), Outcome: outA},
				{PlayerID: b.String(), Outcome: outB},
			},
		}
		if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
			t.Fatalf("ProcessGameFinished: %v", err)
		}
	}
	play("win", "loss")
	play("draw", "draw")
	play(events.OutcomeForfeit, "win")
	play("win", events.OutcomeForfeit)

	for _, tc := range []struct {
		id                  uuid.UUID
		wins, losses, draws int
	}{
		{a, 2, 1, 1},
		{b, 1, 2, 1},
	} {
		r := st.ratings[st.key(tc.id, "tictactoe")]
		if r.Wins != tc.wins || r.Losses != tc.losses || r.Draws != tc.draws {
			t.Errorf("player %s: W/L/D = %d/%d/%d, want %d/%d/%d",
				tc.id, r.Wins, r.Losses, r.Draws, tc.wins, tc.losses, tc.draws)
		}
		if r.GamesPlayed != 4 {
			t.Errorf("player %s: games = %d, want 4", tc.id, r.GamesPlayed)
		}
	}
}

// A redelivered session does not count twice.
func TestProcessGameFinished_RedeliveryDoesNotRecountRecord(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())
	a, b := uuid.New(), uuid.New()
	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: a.String(), Outcome: "win"},
			{PlayerID: b.String(), Outcome: "loss"},
		},
	}
	for range 2 {
		if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
			t.Fatalf("ProcessGameFinished: %v", err)
		}
	}
	if r := st.ratings[st.key(a, "tictactoe")]; r.Wins != 1 || r.Losses != 0 {
		t.Errorf("winner W/L = %d/%d after redelivery, want 1/0", r.Wins, r.Losses)
	}
}

func TestProcessGameFinished_SkipsNonRanked(t *testing.T) {
	st := newMockStore()
	engine := rating.NewDefaultEngine()
	svc := New(st, engine, slog.Default())

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "casual",
		Players: []events.SessionPlayer{
			{PlayerID: uuid.NewString(), Outcome: "win"},
			{PlayerID: uuid.NewString(), Outcome: "loss"},
		},
	}

	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("ProcessGameFinished: %v", err)
	}

	if len(st.upserts) != 0 {
		t.Errorf("expected no upserts for casual mode, got %d", len(st.upserts))
	}
}

func TestProcessGameFinished_SkipsCooperative(t *testing.T) {
	for name, evt := range map[string]events.GameSessionFinished{
		"marked": {
			Cooperative: true,
			Team:        &events.TeamResult{Outcome: "victory", Score: 25, MaxScore: 25},
			Players: []events.SessionPlayer{
				{PlayerID: uuid.NewString(), Outcome: events.OutcomeCooperative},
				{PlayerID: uuid.NewString(), Outcome: events.OutcomeCooperative},
			},
		},
		"outcomes only": {
			Players: []events.SessionPlayer{
				{PlayerID: uuid.NewString(), Outcome: events.OutcomeCooperative},
				{PlayerID: uuid.NewString(), Outcome: events.OutcomeForfeit},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			st := newMockStore()
			svc := New(st, rating.NewDefaultEngine(), slog.Default())
			evt.SessionID = uuid.NewString()
			evt.ResultID = uuid.NewString()
			evt.GameID = "containmentprotocol"
			evt.Mode = "ranked"
			if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
				t.Fatalf("ProcessGameFinished: %v", err)
			}
			if len(st.upserts) != 0 {
				t.Errorf("expected no upserts for a cooperative session, got %d", len(st.upserts))
			}
		})
	}
}

func TestProcessGameFinished_Draw(t *testing.T) {
	st := newMockStore()
	engine := rating.NewDefaultEngine()
	svc := New(st, engine, slog.Default())

	p1 := uuid.New()
	p2 := uuid.New()

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: p1.String(), Outcome: "draw"},
			{PlayerID: p2.String(), Outcome: "draw"},
		},
	}

	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("ProcessGameFinished: %v", err)
	}

	// Both players start at same MMR, draw → delta ≈ 0
	for _, u := range st.upserts {
		delta := u.MMR - rating.DefaultMMR
		if delta > 1 || delta < -1 {
			t.Errorf("draw between equal players should produce ~0 delta, got %f", delta)
		}
	}
}

func TestProcessGameFinished_TooFewPlayers(t *testing.T) {
	st := newMockStore()
	engine := rating.NewDefaultEngine()
	svc := New(st, engine, slog.Default())

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: uuid.NewString(), Outcome: "win"},
		},
	}

	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("ProcessGameFinished should not error for <2 players: %v", err)
	}
	if len(st.upserts) != 0 {
		t.Errorf("expected no upserts for single player, got %d", len(st.upserts))
	}
}

func TestProcessGameFinished_IdempotentOnRedelivery(t *testing.T) {
	st := newMockStore()
	engine := rating.NewDefaultEngine()
	svc := New(st, engine, slog.Default())

	winner := uuid.New()
	loser := uuid.New()

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: winner.String(), Outcome: "win"},
			{PlayerID: loser.String(), Outcome: "loss"},
		},
	}

	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("first ProcessGameFinished: %v", err)
	}
	firstWinnerMMR := st.ratings[st.key(winner, "tictactoe")].MMR
	firstLoserMMR := st.ratings[st.key(loser, "tictactoe")].MMR

	// Same event re-delivered — must be a no-op, not another delta.
	if err := svc.ProcessGameFinished(context.Background(), evt); err != nil {
		t.Fatalf("second ProcessGameFinished: %v", err)
	}

	if got := st.ratings[st.key(winner, "tictactoe")].MMR; got != firstWinnerMMR {
		t.Errorf("winner MMR changed on redelivery: %f -> %f", firstWinnerMMR, got)
	}
	if got := st.ratings[st.key(loser, "tictactoe")].MMR; got != firstLoserMMR {
		t.Errorf("loser MMR changed on redelivery: %f -> %f", firstLoserMMR, got)
	}
	if len(st.history) != 2 {
		t.Errorf("expected 2 history rows after redelivery, got %d", len(st.history))
	}
}

func TestProcessGameFinished_InvalidPlayerID(t *testing.T) {
	st := newMockStore()
	engine := rating.NewDefaultEngine()
	svc := New(st, engine, slog.Default())

	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: "not-a-uuid", Outcome: "win"},
			{PlayerID: uuid.NewString(), Outcome: "loss"},
		},
	}

	if err := svc.ProcessGameFinished(context.Background(), evt); err == nil {
		t.Fatal("expected error for invalid player_id")
	}
}

// A player listed twice is malformed data. The real store would hit the
// UNIQUE(session_id, player_id) constraint and report the session as
// already processed, silently dropping it, so the service must reject it
// up front.
func TestProcessGameFinished_DuplicatePlayerRejected(t *testing.T) {
	st := newMockStore()
	svc := New(st, rating.NewDefaultEngine(), slog.Default())

	p := uuid.NewString()
	evt := events.GameSessionFinished{
		SessionID: uuid.NewString(),
		ResultID:  uuid.NewString(),
		GameID:    "tictactoe",
		Mode:      "ranked",
		Players: []events.SessionPlayer{
			{PlayerID: p, Outcome: "win"},
			{PlayerID: p, Outcome: "loss"},
		},
	}

	err := svc.ProcessGameFinished(context.Background(), evt)
	if err == nil {
		t.Fatal("expected error for duplicate player_id")
	}
	if errors.Is(err, store.ErrSessionAlreadyProcessed) {
		t.Fatalf("duplicate player must not read as an already-processed session: %v", err)
	}
	if len(st.history) != 0 {
		t.Errorf("expected no history rows, got %d", len(st.history))
	}
}
