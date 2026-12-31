package handler

import (
	"bytes"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/shared/domain/rating"
	sharedmw "github.com/recess/shared/middleware"
)

// The replayed display rating matches what the engine stored after each
// game, so the chart ends at the rating the profile shows.
func TestDisplayHistory_MatchesEngine(t *testing.T) {
	engine := rating.NewDefaultEngine()
	me, rival := rating.NewPlayer("me"), rating.NewPlayer("rival")
	var history []store.MMRPoint
	var displays []float64
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i, myRank := range []int{1, 1, 2, 1, 1, 1, 2, 2, 1, 1, 1, 1} {
		rivalRank := 3 - myRank
		_, err := engine.ProcessMatch(&rating.MatchResult{Placements: []rating.Placement{
			{Team: &rating.Team{Players: []*rating.Player{me}}, Rank: myRank},
			{Team: &rating.Team{Players: []*rating.Player{rival}}, Rank: rivalRank},
		}})
		if err != nil {
			t.Fatal(err)
		}
		history = append(history, store.MMRPoint{CreatedAt: t0.Add(time.Duration(i) * time.Hour), MMRAfter: me.MMR})
		displays = append(displays, me.DisplayRating)
	}

	start, points := displayHistory(rating.DefaultConfig(), history, len(history))
	if start != rating.DefaultMMR || len(points) != len(history) {
		t.Fatalf("start %v, %d points", start, len(points))
	}
	for i, p := range points {
		if p.Rating != math.Round(displays[i]) {
			t.Fatalf("point %d = %v, engine stored %v", i, p.Rating, displays[i])
		}
		if !p.CreatedAt.Equal(history[i].CreatedAt) {
			t.Fatalf("point %d time = %v", i, p.CreatedAt)
		}
	}

	// A limit keeps the newest points; start is the rating just before them.
	start, tail := displayHistory(rating.DefaultConfig(), history, 5)
	if len(tail) != 5 || tail[4].Rating != math.Round(displays[len(displays)-1]) {
		t.Fatalf("tail = %+v", tail)
	}
	if start != math.Round(displays[len(displays)-6]) {
		t.Fatalf("start = %v, want %v", start, displays[len(displays)-6])
	}
}

func TestDisplayHistory_Empty(t *testing.T) {
	start, points := displayHistory(rating.DefaultConfig(), nil, 50)
	if start != rating.DefaultMMR || points == nil || len(points) != 0 {
		t.Fatalf("start %v points %#v", start, points)
	}
}

// Anyone authenticated may read a history (ratings are public), the body
// carries display ratings only, and limit is bounded.
func TestHandleRatingHistory(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	firstSession, secondSession := uuid.New(), uuid.New()
	st.history = map[string][]store.MMRPoint{
		st.key(playerID, "tictactoe"): {
			{SessionID: firstSession, CreatedAt: t0, MMRAfter: 1548},
			{SessionID: secondSession, CreatedAt: t0.Add(time.Hour), MMRAfter: 1590},
		},
	}
	router := newTestRouter(st)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/players/"+playerID.String()+"/ratings/tictactoe/history", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeJSON[map[string]any](t, rec)
	if body["total"].(float64) != 2 || body["start_rating"].(float64) != rating.DefaultMMR {
		t.Fatalf("body = %v", body)
	}
	points := body["points"].([]any)
	first := points[0].(map[string]any)
	want := math.Round(rating.DefaultMMR + rating.DisplayConvergenceRate*(1548-rating.DefaultMMR))
	if first["rating"].(float64) != want {
		t.Fatalf("first rating = %v, want %v", first["rating"], want)
	}
	if first["session_id"] != firstSession.String() || points[1].(map[string]any)["session_id"] != secondSession.String() {
		t.Fatalf("points = %v, want each tied to its session", points)
	}
	for _, p := range points {
		for field := range p.(map[string]any) {
			if field != "session_id" && field != "created_at" && field != "rating" {
				t.Errorf("unexpected field %q: MMR must not be exposed", field)
			}
		}
	}

	for _, bad := range []string{"?limit=0", "?limit=201", "?limit=-3"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/players/"+playerID.String()+"/ratings/tictactoe/history"+bad, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", bad, rec.Code)
		}
	}
}

// The response matches get_rating_history.response.json.
func TestHandleRatingHistory_MatchesSchema(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.history = map[string][]store.MMRPoint{
		st.key(playerID, "tictactoe"): {{SessionID: uuid.New(), CreatedAt: time.Now().UTC(), MMRAfter: 1530}},
	}
	rec := httptest.NewRecorder()
	newTestRouter(st).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/players/"+playerID.String()+"/ratings/tictactoe/history", nil))

	reg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// The registry validates bodies through its middleware, so the response
	// is replayed as a request body: 400 means it breaks the schema.
	check := reg.ValidateBody("get_rating_history.response")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	out := httptest.NewRecorder()
	check.ServeHTTP(out, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(rec.Body.Bytes())))
	if out.Code != http.StatusNoContent {
		t.Fatalf("response does not match its schema: %s\n%s", out.Body.String(), rec.Body.String())
	}
}

func TestHandleRatingHistory_Errors(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/players/not-a-uuid/ratings/tictactoe/history", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id: expected 400, got %d", rec.Code)
	}

	st.historyErr = errors.New("db down")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/players/"+uuid.NewString()+"/ratings/tictactoe/history", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("store error: expected 500, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "internal error\n" {
		t.Fatalf("error body leaks details: %q", body)
	}
}
