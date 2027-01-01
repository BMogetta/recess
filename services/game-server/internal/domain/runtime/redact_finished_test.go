package runtime_test

import (
	"errors"
	"testing"

	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/engine/dealrand"
	"github.com/recess/game-server/internal/domain/runtime"
)

// redactingGame hides "secret" from finished states and payloads.
type redactingGame struct{ stubGame }

func (g *redactingGame) RedactFinishedState(state engine.GameState) engine.GameState {
	return engine.GameState{CurrentPlayerID: state.CurrentPlayerID, Data: map[string]any{"turn": state.Data["turn"]}}
}

func (g *redactingGame) RedactFinishedMovePayload(payload map[string]any) map[string]any {
	return map[string]any{"card": payload["card"]}
}

type missingRegistry struct{}

func (missingRegistry) Get(string) (engine.Game, error) { return nil, errors.New("not registered") }

func TestRedactFinished(t *testing.T) {
	state := engine.GameState{CurrentPlayerID: "a", Data: map[string]any{"turn": 3, "secret": "seed", dealrand.StateKey: "deal"}}
	payload := map[string]any{"card": "x", "secret": "kept"}

	svc := runtime.New(newFakeStore(), &fakeRegistry{game: &redactingGame{}}, nil, nil, nil)
	if got := svc.RedactFinishedState("stub", state); got.Data["secret"] != nil || got.Data["turn"] != 3 || got.CurrentPlayerID != "a" {
		t.Errorf("state not redacted: %+v", got)
	}
	if got := svc.RedactFinishedMovePayload("stub", payload); got["secret"] != nil || got["card"] != "x" {
		t.Errorf("payload not redacted: %v", got)
	}

	// Games without the interface, and unknown games, pass through, except
	// for the deal secret.
	for name, reg := range map[string]engine.Registry{
		"plain":   &fakeRegistry{game: &stubGame{}},
		"unknown": missingRegistry{},
	} {
		svc := runtime.New(newFakeStore(), reg, nil, nil, nil)
		got := svc.RedactFinishedState("stub", state)
		if got.Data["secret"] != "seed" || got.Data["turn"] != 3 {
			t.Errorf("%s: state changed: %+v", name, got)
		}
		if _, ok := got.Data[dealrand.StateKey]; ok {
			t.Errorf("%s: the deal secret is served: %+v", name, got)
		}
		if _, ok := state.Data[dealrand.StateKey]; !ok {
			t.Errorf("%s: the input state was mutated", name)
		}
		if got := svc.RedactFinishedMovePayload("stub", payload); got["secret"] != "kept" {
			t.Errorf("%s: payload changed: %v", name, got)
		}
	}
}
