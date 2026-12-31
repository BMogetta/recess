package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/redis/go-redis/v9"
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

// FilterMovePayload hides "secret" from everyone but the mover.
func (g *stubHiddenGame) FilterMovePayload(payload map[string]any, mover, viewer engine.PlayerID) map[string]any {
	if viewer == mover {
		return payload
	}
	out := map[string]any{}
	for k, v := range payload {
		if k != "secret" {
			out[k] = v
		}
	}
	return out
}

// historyFixture is an active casual session of the "hidden" game with alice
// and bob seated, in a public room that allows spectators. friends answers
// the user-service lookup behind the spectator rules (no relations by
// default) and can be replaced by a test.
type historyFixture struct {
	router    http.Handler
	store     *fakeStore
	sessionID uuid.UUID
	roomID    uuid.UUID
	alice     uuid.UUID
	bob       uuid.UUID
	friends   *lobby.FriendLookup
}

func newHistoryFixture(t *testing.T) historyFixture {
	t.Helper()
	return newHistoryFixtureWith(t, nil)
}

// newHistoryFixtureWith builds the fixture with the lobby service and the
// router reading through wrap(store) when wrap is not nil, to inject store
// failures or count reads. The runtime keeps the plain fake store.
func newHistoryFixtureWith(t *testing.T, wrap func(*fakeStore) store.Store) historyFixture {
	t.Helper()
	s := newFakeStore()
	var lobbyStore store.Store = s
	if wrap != nil {
		lobbyStore = wrap(s)
	}
	reg := newFakeRegistry(&stubGame{}, &stubHiddenGame{})
	rt := runtime.New(s, reg, nil, nil, nil)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	ev := events.New(rdb, s)
	friends := new(lobby.FriendLookup)
	*friends = func(context.Context, uuid.UUID) (lobby.ActivityFriends, error) {
		return lobby.ActivityFriends{}, nil
	}
	lob := lobby.New(lobbyStore, reg, lobby.WithFriends(func(ctx context.Context, id uuid.UUID) (lobby.ActivityFriends, error) {
		return (*friends)(ctx, id)
	}))
	router := api.NewRouter(lob, rt, lobbyStore, nil, nil, nil, ev, nil, nil, nil)

	alice, bob := uuid.New(), uuid.New()
	state, _ := json.Marshal(engine.GameState{
		CurrentPlayerID: engine.PlayerID(bob.String()),
		Data: map[string]any{"hands": map[string]any{
			alice.String(): []any{"alice-card"},
			bob.String():   []any{"bob-card"},
		}},
	})
	ctx := context.Background()
	roomID := uuid.New()
	s.RoomPlayers[roomID] = []store.RoomPlayer{{PlayerID: alice, Seat: 0}, {PlayerID: bob, Seat: 1}}
	s.RoomSettings[roomID] = map[string]string{"allow_spectators": "yes", "room_visibility": "public"}
	session, err := s.CreateGameSession(ctx, roomID, "hidden", state, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if _, err := s.RecordMove(ctx, store.RecordMoveParams{
		SessionID: session.ID, PlayerID: alice, Payload: []byte(`{"card":"x","secret":"alice-kept"}`), StateAfter: state, MoveNumber: 1,
	}); err != nil {
		t.Fatalf("record move: %v", err)
	}
	ev.Append(ctx, session.ID, events.TypeMoveApplied, &alice, map[string]any{
		"move_number": 1,
		"payload":     map[string]any{"card": "x", "secret": "alice-kept"},
	})
	return historyFixture{router: router, store: s, sessionID: session.ID, roomID: roomID, alice: alice, bob: bob, friends: friends}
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
		t.Errorf("a spectator should see no hands, got %v", outsider)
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

func (f historyFixture) historyPayload(t *testing.T, caller uuid.UUID) map[string]any {
	t.Helper()
	w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+"/history", caller)
	var moves []struct {
		Payload map[string]any `json:"payload"`
	}
	if err := json.NewDecoder(w.Body).Decode(&moves); err != nil || len(moves) != 1 {
		t.Fatalf("decode moves: %v (len %d)", err, len(moves))
	}
	return moves[0].Payload
}

func (f historyFixture) eventMovePayload(t *testing.T, caller uuid.UUID) map[string]any {
	t.Helper()
	w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+"/events", caller)
	if w.Code != http.StatusOK {
		t.Fatalf("events: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var evts []struct {
		Payload map[string]any `json:"payload"`
	}
	if err := json.NewDecoder(w.Body).Decode(&evts); err != nil || len(evts) != 1 {
		t.Fatalf("decode events: %v (len %d)", err, len(evts))
	}
	move, _ := evts[0].Payload["payload"].(map[string]any)
	return move
}

func TestSessionHistoryAndEvents_ActiveSessionFiltersOthersPayloads(t *testing.T) {
	f := newHistoryFixture(t)

	for name, get := range map[string]func(*testing.T, uuid.UUID) map[string]any{
		"history": f.historyPayload,
		"events":  f.eventMovePayload,
	} {
		if p := get(t, f.bob); p["secret"] != nil || p["card"] != "x" {
			t.Errorf("%s: bob should see the move without its secret, got %v", name, p)
		}
		if p := get(t, f.alice); p["secret"] != "alice-kept" {
			t.Errorf("%s: alice should see her own secret, got %v", name, p)
		}
	}
}

func TestSessionHistory_FinishedSessionReturnsFullPayload(t *testing.T) {
	f := newHistoryFixture(t)
	if err := f.store.FinishSession(context.Background(), f.sessionID); err != nil {
		t.Fatalf("finish session: %v", err)
	}
	if p := f.historyPayload(t, f.bob); p["secret"] != "alice-kept" {
		t.Errorf("finished replay should include the full payload, got %v", p)
	}
}

func TestSessionHistory_UndecodableStateIsDropped(t *testing.T) {
	f := newHistoryFixture(t)
	if _, err := f.store.RecordMove(context.Background(), store.RecordMoveParams{
		SessionID: f.sessionID, PlayerID: f.alice, Payload: []byte(`{}`), StateAfter: []byte(`not json`), MoveNumber: 2,
	}); err != nil {
		t.Fatalf("record move: %v", err)
	}
	w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+"/history", f.bob)
	var moves []struct {
		StateAfter *string `json:"state_after"`
	}
	if err := json.NewDecoder(w.Body).Decode(&moves); err != nil || len(moves) != 2 {
		t.Fatalf("decode moves: %v (len %d)", err, len(moves))
	}
	if moves[1].StateAfter != nil {
		t.Errorf("undecodable state_after must be dropped, got %q", *moves[1].StateAfter)
	}
}
