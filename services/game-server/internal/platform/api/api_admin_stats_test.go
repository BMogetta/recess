package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/platform/store"
)

// statsStore fails the count named by failAt and answers 1 for the others.
type statsStore struct {
	store.Store
	failAt string
}

func (s statsStore) count(name string) (int, error) {
	if s.failAt == name {
		return 0, errors.New("db down")
	}
	return 1, nil
}

func (s statsStore) CountActiveRooms(context.Context) (int, error) { return s.count("rooms") }

func (s statsStore) CountActiveSessions(context.Context) (int, error) {
	return s.count("sessions")
}

func (s statsStore) CountTotalPlayers(context.Context) (int, error) { return s.count("players") }

func (s statsStore) CountSessionsToday(context.Context) (int, error) { return s.count("today") }

func TestSystemStats_StoreFailureAnswers500(t *testing.T) {
	for _, failAt := range []string{"rooms", "sessions", "players", "today"} {
		t.Run(failAt, func(t *testing.T) {
			w := httptest.NewRecorder()
			handleGetSystemStats(statsStore{failAt: failAt}, nil)(w, httptest.NewRequest(http.MethodGet, "/", nil))
			if w.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", w.Code)
			}
			var body map[string]string
			_ = json.Unmarshal(w.Body.Bytes(), &body)
			if body["error"] != "internal error" {
				t.Fatalf("error = %q, want the generic message", body["error"])
			}
		})
	}
}

// activeFailStore fails the active session lookup.
type activeFailStore struct{ store.Store }

func (activeFailStore) ListActiveSessions(context.Context, uuid.UUID) ([]store.GameSession, error) {
	return nil, errors.New("db down")
}

// A failed lookup does not block the player: it reads as no active session.
func TestHasActiveSession_LookupFailureReadsAsNone(t *testing.T) {
	if active, id := hasActiveSession(context.Background(), activeFailStore{}, uuid.New()); active || id != "" {
		t.Fatalf("hasActiveSession = %v, %q; want false, \"\"", active, id)
	}
}

func TestSystemStats_ReportsCounts(t *testing.T) {
	w := httptest.NewRecorder()
	handleGetSystemStats(statsStore{}, nil)(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got systemStatsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ActiveRooms != 1 || got.ActiveSessions != 1 || got.TotalPlayers != 1 || got.TotalSessionsToday != 1 {
		t.Fatalf("stats = %+v, want every count 1", got)
	}
}
