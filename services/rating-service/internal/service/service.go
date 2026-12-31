package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/events"
)

// Service orchestrates rating updates triggered by game.session.finished events.
type Service struct {
	store  store.Store
	engine *rating.Engine
	log    *slog.Logger
}

func New(st store.Store, engine *rating.Engine, log *slog.Logger) *Service {
	return &Service{store: st, engine: engine, log: log}
}

// ProcessGameFinished handles one game.session.finished event.
//
// Each player's rank is SessionPlayer.Rank when the event carries it (a
// placement: 1 for the best, a surrendered player below everyone still
// playing). Events published before Rank existed fall back to the outcome:
//
//	"win"           → rank 1
//	"draw"          → rank 1  (all share rank 1, engine delta ≈ 0 for equal MMRs)
//	"loss"          → rank 2
//	"forfeit"       → rank 2
//
// Cooperative sessions (evt.IsCooperative) are never rated.
//
// The same outcome adds one to the player's wins, draws or losses (forfeit
// counts as a loss), written with the new MMR in one transaction.
func (s *Service) ProcessGameFinished(ctx context.Context, evt events.GameSessionFinished) error {
	if evt.Mode != "ranked" {
		s.log.DebugContext(ctx, "skipping non-ranked session", "session_id", evt.SessionID)
		return nil
	}
	// A cooperative team wins or loses together against the game: there is
	// no opponent to rate against. game-server never starts one ranked, so
	// this only guards against a misconfigured producer.
	if evt.IsCooperative() {
		s.log.WarnContext(ctx, "skipping cooperative session", "session_id", evt.SessionID)
		return nil
	}
	if len(evt.Players) < 2 {
		s.log.WarnContext(ctx, "session has fewer than 2 players, skipping", "session_id", evt.SessionID)
		return nil
	}

	// Parse player UUIDs up front — fail fast on bad data.
	playerIDs := make([]uuid.UUID, len(evt.Players))
	seen := make(map[uuid.UUID]bool, len(evt.Players))
	for i, sp := range evt.Players {
		id, err := uuid.Parse(sp.PlayerID)
		if err != nil {
			return fmt.Errorf("invalid player_id %q: %w", sp.PlayerID, err)
		}
		// A duplicate would trip UNIQUE(session_id, player_id) in the store,
		// which reads as "already processed" and drops the session silently.
		if seen[id] {
			return fmt.Errorf("duplicate player_id %q", sp.PlayerID)
		}
		seen[id] = true
		playerIDs[i] = id
	}

	resultID, err := uuid.Parse(evt.ResultID)
	if err != nil {
		return fmt.Errorf("invalid result_id %q: %w", evt.ResultID, err)
	}
	sessionID, err := uuid.Parse(evt.SessionID)
	if err != nil {
		return fmt.Errorf("invalid session_id %q: %w", evt.SessionID, err)
	}

	// The computation runs inside the store transaction on row-locked
	// ratings, so concurrent events for the same player (two replicas, or a
	// redelivery overlapping the next match) apply one after the other
	// instead of overwriting each other.
	compute := func(ratingsByID map[uuid.UUID]*store.PlayerRating) ([]*store.PlayerRating, []store.HistoryEntry, error) {
		return s.computeUpdates(evt, playerIDs, sessionID, resultID, ratingsByID)
	}

	if err := s.store.ApplyRatings(ctx, evt.GameID, playerIDs, compute); err != nil {
		if errors.Is(err, store.ErrSessionAlreadyProcessed) {
			s.log.InfoContext(ctx, "skipping already-processed session",
				"session_id", evt.SessionID,
				"event_id", evt.EventID,
			)
			return nil
		}
		return fmt.Errorf("persist ratings: %w", err)
	}

	s.log.InfoContext(ctx, "ratings updated",
		"session_id", evt.SessionID,
		"game_id", evt.GameID,
		"players", len(evt.Players),
	)
	return nil
}

// computeUpdates runs the rating engine on the current ratings and returns
// the rows to write.
func (s *Service) computeUpdates(
	evt events.GameSessionFinished,
	playerIDs []uuid.UUID,
	sessionID, resultID uuid.UUID,
	ratingsByID map[uuid.UUID]*store.PlayerRating,
) ([]*store.PlayerRating, []store.HistoryEntry, error) {
	// Build rating.Player values from store rows.
	// Keep mmrBefore snapshot before ProcessMatch mutates the structs.
	mmrBefore := make(map[uuid.UUID]float64, len(playerIDs))
	ratingPlayers := make(map[uuid.UUID]*rating.Player, len(playerIDs))
	for _, id := range playerIDs {
		row := ratingsByID[id]
		mmrBefore[id] = row.MMR
		ratingPlayers[id] = &rating.Player{
			ID:            id.String(),
			MMR:           row.MMR,
			DisplayRating: row.DisplayRating,
			GamesPlayed:   row.GamesPlayed,
			WinStreak:     row.WinStreak,
			LossStreak:    row.LossStreak,
		}
	}

	// Build MatchResult — each SessionPlayer is a solo team (1v1 / FFA individuals).
	placements := make([]rating.Placement, len(evt.Players))
	for i, sp := range evt.Players {
		id := playerIDs[i]
		placements[i] = rating.Placement{
			Team: &rating.Team{Players: []*rating.Player{ratingPlayers[id]}},
			Rank: playerRank(sp),
		}
	}

	result := &rating.MatchResult{Placements: placements}
	if err := result.Validate(); err != nil {
		return nil, nil, fmt.Errorf("invalid match result: %w", err)
	}

	// ProcessMatch mutates ratingPlayers values in-place.
	deltas, err := s.engine.ProcessMatch(result)
	if err != nil {
		return nil, nil, fmt.Errorf("process match: %w", err)
	}

	updates := make([]*store.PlayerRating, 0, len(playerIDs))
	history := make([]store.HistoryEntry, 0, len(playerIDs))
	for i, id := range playerIDs {
		rp := ratingPlayers[id]
		row := ratingsByID[id]
		wins, losses, draws := row.Wins, row.Losses, row.Draws
		switch outcomeRecord(evt.Players[i].Outcome) {
		case recordWin:
			wins++
		case recordDraw:
			draws++
		default:
			losses++
		}
		updates = append(updates, &store.PlayerRating{
			PlayerID:      id,
			GameID:        evt.GameID,
			MMR:           rp.MMR,
			DisplayRating: rp.DisplayRating,
			GamesPlayed:   rp.GamesPlayed,
			WinStreak:     rp.WinStreak,
			LossStreak:    rp.LossStreak,
			Wins:          wins,
			Losses:        losses,
			Draws:         draws,
		})
		history = append(history, store.HistoryEntry{
			PlayerID:  id,
			GameID:    evt.GameID,
			SessionID: sessionID,
			ResultID:  resultID,
			MMRBefore: mmrBefore[id],
			MMRAfter:  rp.MMR,
			Delta:     deltas[rp.ID],
		})
	}
	return updates, history, nil
}

// record is the count a session outcome adds one to.
type record int

const (
	recordLoss record = iota
	recordWin
	recordDraw
)

// outcomeRecord maps a per-player outcome to the count it adds to. It follows
// outcomeToRank: anything that is not a win or a draw (loss, forfeit) ranks
// last, so it counts as a loss.
func outcomeRecord(outcome string) record {
	switch outcome {
	case "win":
		return recordWin
	case "draw":
		return recordDraw
	default:
		return recordLoss
	}
}

func playerRank(sp events.SessionPlayer) int {
	if sp.Rank > 0 {
		return sp.Rank
	}
	return outcomeToRank(sp.Outcome)
}

func outcomeToRank(outcome string) int {
	switch outcome {
	case "win", "draw":
		return 1
	default: // "loss", "forfeit"
		return 2
	}
}
