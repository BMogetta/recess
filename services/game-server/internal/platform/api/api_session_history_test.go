package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/store"
)

// stubHiddenGame keeps each player's hand under data.hands and implements
// StateFilter so a player only sees their own hand.
type stubHiddenGame struct{ stubGame }

func (g *stubHiddenGame) ID() string { return "hidden" }

func (g *stubHiddenGame) FilterState(state engine.GameState, playerID engine.PlayerID) engine.GameState {
	hands, _ := state.Data["hands"].(map[string]any)
	visible := map[string]any{}
	if h, ok := hands[string(playerID)]; ok {
		visible[string(playerID)] = h
	}
	return engine.GameState{
		CurrentPlayerID: state.CurrentPlayerID,
		Data:            map[string]any{"hands": visible},
	}
}

type historyFixture struct {
	router    http.Handler
	store     *fakeStore
	sessionID uuid.UUID
	alice     uuid.UUID
	bob       uuid.UUID
}

func newHistoryFixture(t *testing.T) historyFixture {
	t.Helper()
	s := newFakeStore()
	reg := newFakeRegistry(&stubGame{}, &stubHiddenGame{})
	rt := runtime.New(s, reg, nil, nil, nil)
	router := api.NewRouter(lobby.New(s, reg), rt, s, nil, nil, nil, nil, nil, nil, nil, nil)

	alice, bob := uuid.New(), uuid.New()
	state, _ := json.Marshal(engine.GameState{
		CurrentPlayerID: engine.PlayerID(bob.String()),
		Data: map[string]any{"hands": map[string]any{
			alice.String(): []any{"alice-card"},
			bob.String():   []any{"bob-card"},
		}},
	})
	ctx := context.Background()
	session, err := s.CreateGameSession(ctx, uuid.New(), "hidden", state, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := s.RecordMove(ctx, store.RecordMoveParams{
		SessionID: session.ID, PlayerID: alice, Payload: []byte(`{}`), StateAfter: state, MoveNumber: 1,
	}); err != nil {
		t.Fatalf("record move: %v", err)
	}
	return historyFixture{router: router, store: s, sessionID: session.ID, alice: alice, bob: bob}
}

func (f historyFixture) hands(t *testing.T, caller uuid.UUID) map[string]any {
	t.Helper()
	w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+"/history", caller)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var moves []struct {
		StateAfter string `json:"state_after"`
	}
	if err := json.NewDecoder(w.Body).Decode(&moves); err != nil || len(moves) != 1 {
		t.Fatalf("decode moves: %v (len %d)", err, len(moves))
	}
	raw, err := base64.StdEncoding.DecodeString(moves[0].StateAfter)
	if err != nil {
		t.Fatalf("decode state_after: %v", err)
	}
	var st engine.GameState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("unmarshal state_after: %v", err)
	}
	hands, _ := st.Data["hands"].(map[string]any)
	return hands
}

func TestGetSessionHistory_ActiveSessionFiltersOtherHands(t *testing.T) {
	f := newHistoryFixture(t)

	hands := f.hands(t, f.bob)
	if _, ok := hands[f.alice.String()]; ok {
		t.Errorf("bob can see alice's hand in an active session: %v", hands)
	}
	if _, ok := hands[f.bob.String()]; !ok {
		t.Errorf("bob should still see his own hand: %v", hands)
	}

	if outsider := f.hands(t, uuid.New()); len(outsider) != 0 {
		t.Errorf("a non-participant should see no hands, got %v", outsider)
	}
}

func TestGetSessionHistory_FinishedSessionReturnsFullState(t *testing.T) {
	f := newHistoryFixture(t)
	if err := f.store.FinishSession(context.Background(), f.sessionID); err != nil {
		t.Fatalf("finish session: %v", err)
	}

	hands := f.hands(t, f.bob)
	if len(hands) != 2 {
		t.Errorf("finished session replay should include both hands, got %v", hands)
	}
}

func TestGetSessionHistory_UnknownSession(t *testing.T) {
	router, _ := newTestRouter(t)

	w := getJSON(t, router, "/api/v1/sessions/"+uuid.New().String()+"/history")
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}
