package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/recess/game-server/games/forgedprovenance"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/events"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/redis/go-redis/v9"
)

// redactionFixture is a finished Forged Provenance session in which both
// kinds of loss happened: seat 0 lost a tile at random to a rival's forgery
// and seat 1 chose to lose their own forgery. Its moves, their states and
// the move events are recorded as the runtime records them.
type redactionFixture struct {
	router    http.Handler
	store     *fakeStore
	sessionID uuid.UUID
	seats     []uuid.UUID
}

func newRedactionFixture(t *testing.T) redactionFixture {
	t.Helper()
	game := &forgedprovenance.ForgedProvenance{}
	s := newFakeStore()
	reg := newFakeRegistry(game)
	rt := runtime.New(s, reg, nil, nil, nil)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	ev := events.New(rdb, s)
	lob := lobby.New(s, reg)
	router := api.NewRouter(lob, rt, s, nil, nil, ev, nil, nil, nil)

	seats := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	players := make([]engine.Player, len(seats))
	for i, id := range seats {
		players[i] = engine.Player{ID: engine.PlayerID(id.String())}
	}
	state, err := game.Init(players)
	if err != nil {
		t.Fatal(err)
	}
	type played struct {
		player     uuid.UUID
		payload    map[string]any
		stateAfter engine.GameState
	}
	var moves []played
	play := func(seat int, payload map[string]any) {
		t.Helper()
		m := engine.Move{PlayerID: engine.PlayerID(seats[seat].String()), Payload: payload}
		if err := game.ValidateMove(state, m); err != nil {
			t.Fatalf("seat %d %v: %v", seat, payload, err)
		}
		if state, err = game.ApplyMove(state, m); err != nil {
			t.Fatalf("apply seat %d %v: %v", seat, payload, err)
		}
		moves = append(moves, played{seats[seat], payload, state})
	}
	place := func(tile string) map[string]any { return map[string]any{"action": "place", "tile": tile} }
	bid := func(n int) map[string]any { return map[string]any{"action": "bid", "amount": n} }
	pass := map[string]any{"action": "pass"}
	lastAppraisal := func() map[string]any {
		a, _ := state.Data["last_appraisal"].(map[string]any)
		return a
	}

	// Round 1: seat 0 bids 2, reveals its own relic and then seat 1's
	// forgery, and loses a tile at random.
	play(0, place("relic"))
	play(1, place("forgery"))
	play(2, place("relic"))
	play(0, bid(2))
	play(1, pass)
	play(2, pass)
	play(0, map[string]any{"action": "reveal", "owner": seats[1].String()})
	if a := lastAppraisal(); a["lost_tile"] == "" || a["lost"] != true {
		t.Fatalf("round 1 should end with a random loss, got %v", a)
	}
	// Round 2: seat 1 wins the bidding on its own forgery and discards it.
	hand0, _ := state.Data["hands"].(map[string]any)[seats[0].String()].([]any)
	play(0, place(hand0[0].(string)))
	play(1, place("forgery"))
	play(2, place("relic"))
	play(0, bid(1))
	play(1, bid(2))
	play(2, pass)
	play(0, pass)
	play(1, map[string]any{"action": "discard", "tile": "forgery"})
	if a := lastAppraisal(); a["lost_tile"] != "forgery" {
		t.Fatalf("round 2 should end with seat 1 losing its forgery, got %v", a)
	}

	final, _ := json.Marshal(state)
	roomID := uuid.New()
	ctx := context.Background()
	rps := make([]store.RoomPlayer, len(seats))
	for i, id := range seats {
		rps[i] = store.RoomPlayer{PlayerID: id, Seat: i}
	}
	s.RoomPlayers[roomID] = rps
	session, err := s.CreateGameSession(ctx, roomID, game.ID(), final, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	for i, m := range moves {
		payload, _ := json.Marshal(m.payload)
		after, _ := json.Marshal(m.stateAfter)
		if _, err := s.RecordMove(ctx, store.RecordMoveParams{
			SessionID: session.ID, PlayerID: m.player, Payload: payload, StateAfter: after, MoveNumber: i + 1,
		}); err != nil {
			t.Fatalf("record move: %v", err)
		}
		player := m.player
		ev.Append(ctx, session.ID, events.TypeMoveApplied, &player, map[string]any{
			"move_number": i + 1,
			"payload":     m.payload,
		})
	}
	if err := s.FinishSession(ctx, session.ID); err != nil {
		t.Fatalf("finish session: %v", err)
	}
	return redactionFixture{router: router, store: s, sessionID: session.ID, seats: seats}
}

func (f redactionFixture) get(t *testing.T, path string, caller uuid.UUID) []byte {
	t.Helper()
	w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+path, caller)
	if w.Code != http.StatusOK {
		t.Fatalf("%s: expected 200, got %d: %s", path, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}

// readers are the players (both losers and the third seat) and an
// outsider: the redaction holds for every reader of a finished session.
func (f redactionFixture) readers() []uuid.UUID {
	return append(append([]uuid.UUID{}, f.seats...), uuid.New())
}

// assertNoFinishedSecret fails when a Forged Provenance state names a lost
// tile, carries the deal secret, or shows the tiles of a player who lost one.
func assertNoFinishedSecret(t *testing.T, where string, data map[string]any) {
	t.Helper()
	if _, ok := data["deal_secret"]; ok {
		t.Errorf("%s: the deal secret is served", where)
	}
	if a, ok := data["last_appraisal"].(map[string]any); ok && a["lost_tile"] != "" {
		t.Errorf("%s: the lost tile is served: %v", where, a["lost_tile"])
	}
	counts, _ := data["tile_counts"].(map[string]any)
	for _, key := range []string{"hands", "stacks"} {
		byPlayer, _ := data[key].(map[string]any)
		for p, tiles := range byPlayer {
			if n, _ := counts[p].(float64); n < 4 {
				if l, _ := tiles.([]any); len(l) > 0 {
					t.Errorf("%s: %s of a player who lost a tile are served: %v", where, key, l)
				}
			}
		}
	}
}

func assertNoTile(t *testing.T, where string, payload any) {
	t.Helper()
	if p, ok := payload.(map[string]any); ok {
		if _, has := p["tile"]; has {
			t.Errorf("%s: a move payload names a tile: %v", where, p)
		}
	}
}

func TestFinishedRedaction_HistoryHidesLostTiles(t *testing.T) {
	f := newRedactionFixture(t)
	for _, caller := range f.readers() {
		var moves []struct {
			Payload    any    `json:"payload"`
			StateAfter string `json:"state_after"`
		}
		if err := json.Unmarshal(f.get(t, "/history", caller), &moves); err != nil || len(moves) != 15 {
			t.Fatalf("decode history: %v (len %d)", err, len(moves))
		}
		sawLoss, sawFullHand := false, false
		for i, m := range moves {
			assertNoTile(t, "history", m.Payload)
			raw, err := base64.StdEncoding.DecodeString(m.StateAfter)
			if err != nil || len(raw) == 0 {
				t.Fatalf("move %d: state_after %q: %v", i+1, m.StateAfter, err)
			}
			var st engine.GameState
			if err := json.Unmarshal(raw, &st); err != nil {
				t.Fatalf("move %d: %v", i+1, err)
			}
			assertNoFinishedSecret(t, "history state_after", st.Data)
			if a, ok := st.Data["last_appraisal"].(map[string]any); ok && a["lost"] == true {
				sawLoss = true
			}
			// Seat 2 never lost a tile: the replay keeps its hand.
			if hands, _ := st.Data["hands"].(map[string]any); hands != nil {
				if h, _ := hands[f.seats[2].String()].([]any); len(h) > 0 {
					sawFullHand = true
				}
			}
		}
		if !sawLoss {
			t.Error("the replay must still say that a tile was lost")
		}
		if !sawFullHand {
			t.Error("the replay must keep the hand of a player who lost nothing")
		}
	}
}

func TestFinishedRedaction_EventsHideLostTiles(t *testing.T) {
	f := newRedactionFixture(t)
	for _, caller := range f.readers() {
		var evts []struct {
			Payload map[string]any `json:"payload"`
		}
		if err := json.Unmarshal(f.get(t, "/events", caller), &evts); err != nil || len(evts) != 15 {
			t.Fatalf("decode events: %v (len %d)", err, len(evts))
		}
		for _, e := range evts {
			if e.Payload["payload"] == nil {
				t.Fatalf("a move event lost its move: %v", e.Payload)
			}
			assertNoTile(t, "events", e.Payload["payload"])
		}
	}
}

func TestFinishedRedaction_SessionHidesLostTiles(t *testing.T) {
	f := newRedactionFixture(t)
	for _, caller := range f.readers() {
		var resp struct {
			State engine.GameState `json:"state"`
		}
		if err := json.Unmarshal(f.get(t, "", caller), &resp); err != nil {
			t.Fatalf("decode session: %v", err)
		}
		// Seat 1 is the last appraiser: its own view named the tile it lost
		// while the game ran.
		assertNoFinishedSecret(t, "session state", resp.State.Data)
	}
}

func TestFinishedRedaction_UndecodableStateIsDropped(t *testing.T) {
	f := newRedactionFixture(t)
	if _, err := f.store.RecordMove(context.Background(), store.RecordMoveParams{
		SessionID: f.sessionID, PlayerID: f.seats[0], Payload: []byte(`{}`), StateAfter: []byte(`not json`), MoveNumber: 16,
	}); err != nil {
		t.Fatalf("record move: %v", err)
	}
	var moves []struct {
		StateAfter *string `json:"state_after"`
	}
	if err := json.Unmarshal(f.get(t, "/history", f.seats[0]), &moves); err != nil || len(moves) != 16 {
		t.Fatalf("decode history: %v (len %d)", err, len(moves))
	}
	if moves[15].StateAfter != nil {
		t.Errorf("an undecodable finished state must be dropped, got %q", *moves[15].StateAfter)
	}
}

// TestFinishedRedaction_OtherGamesReplayAsStored checks that a game without
// engine.FinishedRedactor serves a finished session's moves and events byte
// for byte as stored.
func TestFinishedRedaction_OtherGamesReplayAsStored(t *testing.T) {
	f := newHistoryFixture(t)
	if err := f.store.FinishSession(context.Background(), f.sessionID); err != nil {
		t.Fatalf("finish session: %v", err)
	}
	stored, err := f.store.ListSessionMoves(context.Background(), f.sessionID, 50, 0)
	if err != nil || len(stored) != 1 {
		t.Fatalf("stored moves: %v (len %d)", err, len(stored))
	}
	for _, caller := range []uuid.UUID{f.alice, f.bob, uuid.New()} {
		w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+"/history", caller)
		var moves []struct {
			Payload    json.RawMessage `json:"payload"`
			StateAfter string          `json:"state_after"`
		}
		if err := json.NewDecoder(w.Body).Decode(&moves); err != nil || len(moves) != 1 {
			t.Fatalf("decode history: %v (len %d)", err, len(moves))
		}
		if moves[0].StateAfter != base64.StdEncoding.EncodeToString(stored[0].StateAfter) {
			t.Errorf("state_after changed: %s", moves[0].StateAfter)
		}
		if !jsonEqual(t, moves[0].Payload, stored[0].Payload) {
			t.Errorf("payload changed: %s", moves[0].Payload)
		}
		if p := f.eventMovePayload(t, caller); p["secret"] != "alice-kept" || p["card"] != "x" {
			t.Errorf("event payload changed: %v", p)
		}
	}
}

// TestDealSecret_NeverServed checks that the deal secret a game keeps in its
// state (dealrand.StateKey) is never served: not in the session state, and
// not in a move's state_after while the session runs or once it is a replay,
// for a game without engine.FinishedRedactor too.
func TestDealSecret_NeverServed(t *testing.T) {
	f := newHistoryFixture(t)
	ctx := context.Background()
	const secret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" // gitleaks:allow (test fixture, not a secret)
	withSecret, _ := json.Marshal(engine.GameState{
		CurrentPlayerID: engine.PlayerID(f.alice.String()),
		Data: map[string]any{
			"hands":           map[string]any{f.alice.String(): []any{"a"}, f.bob.String(): []any{"b"}},
			dealrand.StateKey: secret,
		},
	})
	if _, err := f.store.RecordMove(ctx, store.RecordMoveParams{
		SessionID: f.sessionID, PlayerID: f.bob, Payload: []byte(`{}`), StateAfter: withSecret, MoveNumber: 2,
	}); err != nil {
		t.Fatalf("record move: %v", err)
	}
	live, err := f.store.CreateGameSession(ctx, f.roomID, "hidden", withSecret, nil, store.SessionModeCasual)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	assertNoSecret := func(where string, body string) {
		t.Helper()
		if strings.Contains(body, secret) || strings.Contains(body, dealrand.StateKey) {
			t.Errorf("%s serves the deal secret", where)
		}
	}
	decodedHistory := func(caller uuid.UUID) string {
		t.Helper()
		w := getJSON(t, f.router, "/api/v1/sessions/"+f.sessionID.String()+"/history", caller)
		var moves []struct {
			StateAfter string `json:"state_after"`
		}
		if err := json.NewDecoder(w.Body).Decode(&moves); err != nil || len(moves) != 2 {
			t.Fatalf("decode history: %v (len %d)", err, len(moves))
		}
		raw, err := base64.StdEncoding.DecodeString(moves[1].StateAfter)
		if err != nil || len(raw) == 0 {
			t.Fatalf("state_after: %v (len %d)", err, len(raw))
		}
		return string(raw)
	}

	assertNoSecret("active history", decodedHistory(f.alice))
	w := getJSON(t, f.router, "/api/v1/sessions/"+live.ID.String(), f.alice)
	if w.Code != http.StatusOK {
		t.Fatalf("get session: %d %s", w.Code, w.Body.String())
	}
	assertNoSecret("session state", w.Body.String())

	if err := f.store.FinishSession(ctx, f.sessionID); err != nil {
		t.Fatalf("finish session: %v", err)
	}
	for _, caller := range []uuid.UUID{f.alice, f.bob, uuid.New()} {
		assertNoSecret("finished history", decodedHistory(caller))
	}
}

// jsonEqual compares two JSON documents after compacting them, since the
// stored bytes and the response differ only in whitespace.
func jsonEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	var ca, cb bytes.Buffer
	if err := json.Compact(&ca, a); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&cb, b); err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(ca.Bytes(), cb.Bytes())
}
