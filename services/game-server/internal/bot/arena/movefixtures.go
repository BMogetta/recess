package arena

import (
	"encoding/json"
	"math/rand"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// MoveFixturesFile is where each game keeps the move payloads its frontend
// renderer sends, relative to the game's package directory. The frontend
// tests build every payload with the named builder and arguments and require
// exactly this payload; CheckMoveFixtures applies each one on the engine. A
// field renamed on either side fails one of the two.
const MoveFixturesFile = "testdata/moves.json"

// MoveFixture is one move payload a frontend move builder produces.
type MoveFixture struct {
	// Builder names the frontend function that builds the payload.
	Builder string `json:"builder"`
	// Args are the builder's arguments, in order.
	Args []any `json:"args"`
	// Payload is the move as the server receives it.
	Payload map[string]any `json:"payload"`
}

// LoadMoveFixtures reads MoveFixturesFile from the test's package directory.
func LoadMoveFixtures(t testing.TB) []MoveFixture {
	t.Helper()
	raw, err := os.ReadFile(MoveFixturesFile)
	if err != nil {
		t.Fatalf("read move fixtures: %v", err)
	}
	var fixtures []MoveFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("decode %s: %v", MoveFixturesFile, err)
	}
	if len(fixtures) == 0 {
		t.Fatalf("%s lists no moves", MoveFixturesFile)
	}
	return fixtures
}

// MoveFixtureSearch plays seeded random games of Game to find a state for
// each move fixture.
type MoveFixtureSearch struct {
	Game engine.Game
	// Deal builds the starting state of the game with this seed.
	Deal func(seed int64) (engine.GameState, error)
	// Adapter lists each state's legal moves (ValidMoves): the payloads the
	// engine itself produces.
	Adapter bot.BotAdapter
	// Games caps the games searched. Zero means 200.
	Games int
}

// CheckMoveFixtures plays seeded games with random legal moves and, for each
// fixture, looks for a state whose legal moves include the fixture payload
// exactly (compared as JSON). In the first such state it applies the
// fixture's payload, decoded from JSON as the server decodes a request, with
// ValidateMove and ApplyMove. A fixture that no state offers, or that the
// engine refuses, fails: the engine no longer reads the payload the frontend
// sends.
func CheckMoveFixtures(t testing.TB, s MoveFixtureSearch, fixtures []MoveFixture) {
	t.Helper()
	games := s.Games
	if games == 0 {
		games = 200
	}
	want := make([]string, len(fixtures))
	for i, f := range fixtures {
		want[i] = canonicalJSON(t, f.Payload)
	}
	shapes := make([]string, len(fixtures))
	for i, f := range fixtures {
		shapes[i] = shapeOf(f.Payload)
	}
	// near holds, for a fixture not found yet, a legal payload of the same
	// shape (action, card and keys), to show what the engine offers instead.
	near := make([]string, len(fixtures))
	found := make([]bool, len(fixtures))
	left := len(fixtures)
	for seed := int64(0); seed < int64(games) && left > 0; seed++ {
		state, err := s.Deal(seed)
		if err != nil {
			t.Fatalf("deal %d: %v", seed, err)
		}
		rng := rand.New(rand.NewSource(seed)) //nolint:gosec // G404: reproducible test games, not security
		for ply := 0; ply < 2000 && left > 0; ply++ {
			if over, _ := s.Game.IsOver(state); over {
				break
			}
			movers := engine.SimultaneousPlayers(s.Game, state)
			if len(movers) == 0 {
				movers = []engine.PlayerID{state.CurrentPlayerID}
			}
			chosen := make([]engine.Move, 0, len(movers))
			for _, p := range movers {
				view := state
				view.CurrentPlayerID = p
				legal := s.Adapter.ValidMoves(bot.NewBotState(view))
				if len(legal) == 0 {
					break
				}
				payloads := make([]map[string]any, len(legal))
				for j, m := range legal {
					if payloads[j], err = m.Payload(); err != nil {
						t.Fatalf("legal move %s: %v", m, err)
					}
				}
				for _, payload := range payloads {
					got := canonicalJSON(t, payload)
					shape := shapeOf(payload)
					for i := range fixtures {
						if found[i] {
							continue
						}
						if got != want[i] {
							if near[i] == "" && shape == shapes[i] {
								near[i] = got
							}
							continue
						}
						applyFixture(t, s.Game, state, p, fixtures[i], want[i])
						found[i] = true
						left--
					}
				}
				chosen = append(chosen, engine.Move{PlayerID: p, Payload: payloads[rng.Intn(len(payloads))]})
			}
			if len(chosen) < len(movers) {
				break
			}
			for _, m := range chosen {
				if state, err = s.Game.ApplyMove(state, m); err != nil {
					t.Fatalf("seed %d ply %d: apply %v: %v", seed, ply, m.Payload, err)
				}
			}
		}
	}
	for i, f := range fixtures {
		if !found[i] {
			t.Errorf("%s%v: no state in %d games offered %s as a legal move (same shape seen: %q)", f.Builder, f.Args, games, want[i], near[i])
		}
	}
}

// applyFixture applies the fixture's payload, decoded from JSON the way the
// server decodes a move request, for player in state.
// raw is the payload's canonical JSON.
func applyFixture(t testing.TB, game engine.Game, state engine.GameState, player engine.PlayerID, f MoveFixture, raw string) {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	move := engine.Move{PlayerID: player, Payload: payload}
	if err := game.ValidateMove(state, move); err != nil {
		t.Errorf("%s%v: engine refuses %s: %v", f.Builder, f.Args, raw, err)
		return
	}
	if _, err := game.ApplyMove(state, move); err != nil {
		t.Errorf("%s%v: engine cannot apply %s: %v", f.Builder, f.Args, raw, err)
	}
}

// shapeOf is a payload's sorted keys plus its action and card, the part of
// a move that depends least on the deal.
func shapeOf(payload map[string]any) string {
	keys := make([]string, 0, len(payload))
	for k := range payload {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	action, _ := payload["action"].(string)
	card, _ := payload["card"].(string)
	return action + " " + card + " " + strings.Join(keys, ",")
}

// canonicalJSON encodes v with sorted keys and JSON number types, so a
// payload built in Go compares equal to the same payload read from a file.
func canonicalJSON(t testing.TB, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(generic)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
