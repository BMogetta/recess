package arena

import (
	"fmt"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
)

// recorder is a testing.TB that records failures instead of failing.
type recorder struct {
	testing.TB
	failed bool
	msg    string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, args ...any) {
	r.failed, r.msg = true, fmt.Sprintf(format, args...)
	panic(r)
}

func (r *recorder) Fatal(args ...any) { r.Fatalf("%v", fmt.Sprint(args...)) }

func (r *recorder) Errorf(format string, args ...any) {
	r.failed, r.msg = true, fmt.Sprintf(format, args...)
}

// run calls check with a recorder and reports whether it failed.
func run(t *testing.T, check func(tb testing.TB)) (failed bool) {
	r := &recorder{TB: t}
	defer func() {
		if p := recover(); p != nil && p != any(r) {
			panic(p)
		}
		failed = r.failed
	}()
	check(r)
	return r.failed
}

type sim struct {
	cards []int
	seen  map[string]bool
	n     int
}

// shallowState is a broken bot state: Clone copies the struct but shares
// its slice and map with the original.
type shallowState struct{ s *sim }

func (st *shallowState) Clone() bot.BotGameState {
	c := *st.s
	return &shallowState{s: &c}
}

func (st *shallowState) EngineState() engine.GameState {
	return engine.GameState{Data: map[string]any{"n": st.s.n}}
}

type deepState struct{ s *sim }

func (st *deepState) Clone() bot.BotGameState {
	c := *st.s
	c.cards = append([]int(nil), st.s.cards...)
	c.seen = map[string]bool{}
	for k, v := range st.s.seen {
		c.seen[k] = v
	}
	return &deepState{s: &c}
}

func (st *deepState) EngineState() engine.GameState {
	return engine.GameState{Data: map[string]any{"n": st.s.n}}
}

func newSim() *sim { return &sim{cards: []int{1, 2}, seen: map[string]bool{"a": true}, n: 3} }

func TestCheckSimClone_CatchesSharedMemory(t *testing.T) {
	if raceEnabled {
		// The shared slice is also a data race, which the detector reports
		// as a failure of this test before the check can.
		t.Skip("the broken clone races by design")
	}
	if !run(t, func(tb testing.TB) { CheckSimClone(tb, &shallowState{s: newSim()}) }) {
		t.Fatal("a clone sharing a slice and a map with its source passed")
	}
	if run(t, func(tb testing.TB) { CheckSimClone(tb, &deepState{s: newSim()}) }) {
		t.Fatal("a correct deep clone failed")
	}
}

func TestCheckEngineClone_CatchesTypeDrift(t *testing.T) {
	// The generic clone must return the JSON shapes, so a typed board must
	// come back as []any. A correct state passes.
	st := engine.GameState{CurrentPlayerID: "p1", Data: map[string]any{"board": [9]string{"X"}, "n": 2}}
	if run(t, func(tb testing.TB) { CheckEngineClone(tb, st) }) {
		t.Fatal("the generic clone diverged from the JSON round-trip")
	}
}

func TestDump_FollowsPointersAndSortsMaps(t *testing.T) {
	a := &sim{cards: []int{1}, seen: map[string]bool{"x": true, "y": false}}
	b := &sim{cards: []int{1}, seen: map[string]bool{"y": false, "x": true}}
	if Dump(a) != Dump(b) {
		t.Fatalf("equal values dump differently:\n%s\n%s", Dump(a), Dump(b))
	}
	b.cards[0] = 2
	if Dump(a) == Dump(b) {
		t.Fatal("different values dump alike")
	}
}
