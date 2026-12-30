package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/avatar"
)

type fakeAvatarSource struct {
	calls [][]string
	err   error
}

func (f *fakeAvatarSource) Avatars(_ context.Context, ids []string) (map[string]avatar.Spec, error) {
	f.calls = append(f.calls, append([]string(nil), ids...))
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]avatar.Spec, len(ids))
	for _, id := range ids {
		out[id] = avatar.Default(id)
	}
	return out, nil
}

type leaderboardBody struct {
	Entries []struct {
		PlayerID string       `json:"player_id"`
		Avatar   *avatar.Spec `json:"avatar"`
	} `json:"entries"`
}

func leaderboardWith(t *testing.T, src AvatarSource, rows int) (leaderboardBody, int) {
	t.Helper()
	st := newMockStore()
	for i := range rows {
		st.leaderboard = append(st.leaderboard, &store.LeaderboardRow{
			PlayerRating: store.PlayerRating{PlayerID: uuid.New(), GameID: "tictactoe", DisplayRating: float64(1800 - i), GamesPlayed: 20},
			Username:     "p",
		})
	}
	r := chi.NewRouter()
	New(st, slog.Default(), src).RegisterRoutes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ratings/tictactoe/leaderboard", nil))
	return decodeJSON[leaderboardBody](t, rec), rec.Code
}

func TestHandleLeaderboard_EntriesCarryAvatars(t *testing.T) {
	src := &fakeAvatarSource{}
	body, code := leaderboardWith(t, src, 3)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(body.Entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(body.Entries))
	}
	for _, e := range body.Entries {
		if e.Avatar == nil || !avatar.Equal(*e.Avatar, avatar.Default(e.PlayerID)) {
			t.Errorf("entry %s: missing or wrong avatar", e.PlayerID)
		}
	}
	if len(src.calls) != 1 || len(src.calls[0]) != 3 {
		t.Fatalf("avatar calls = %v, want one call with the whole page", src.calls)
	}
}

func TestHandleLeaderboard_ServedWithoutAvatarsWhenUserServiceFails(t *testing.T) {
	body, code := leaderboardWith(t, &fakeAvatarSource{err: errors.New("unavailable")}, 2)
	if code != http.StatusOK {
		t.Fatalf("expected 200 without avatars, got %d", code)
	}
	if len(body.Entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(body.Entries))
	}
	for _, e := range body.Entries {
		if e.Avatar != nil {
			t.Errorf("entry %s: want no avatar when user-service fails", e.PlayerID)
		}
	}
}

func TestHandleLeaderboard_EmptyPageSkipsAvatarCall(t *testing.T) {
	src := &fakeAvatarSource{}
	if _, code := leaderboardWith(t, src, 0); code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(src.calls) != 0 {
		t.Fatalf("an empty page must not call user-service, got %v", src.calls)
	}
}
