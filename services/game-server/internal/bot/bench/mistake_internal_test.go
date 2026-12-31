package bench

import (
	"context"
	"math"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// pickGame is a one-move game: the mover picks win, draw or lose and the
// game ends. offer is what ValidMoves lists, so a test can prune a legal
// move the way a real adapter does.
type pickGame struct{ offer []string }

func pick(s string) bot.BotMove { return bot.BotMove(`{"pick":"` + s + `"}`) }

func (a pickGame) ValidMoves(s bot.BotGameState) []bot.BotMove {
	if a.IsTerminal(s) {
		return nil
	}
	out := make([]bot.BotMove, len(a.offer))
	for i, o := range a.offer {
		out[i] = pick(o)
	}
	return out
}

func (pickGame) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	p, _ := m.Payload()
	return bot.NewBotState(engine.GameState{CurrentPlayerID: "p2", Data: map[string]any{"picked": p["pick"]}})
}

func (pickGame) IsTerminal(s bot.BotGameState) bool {
	v, _ := s.EngineState().Data["picked"].(string)
	return v != ""
}

func (pickGame) Result(s bot.BotGameState, _ engine.PlayerID) float64 {
	switch s.EngineState().Data["picked"] {
	case "win":
		return 1
	case "draw":
		return 0.5
	}
	return 0
}

func (pickGame) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return s.EngineState().CurrentPlayerID
}

func (pickGame) Determinize(s bot.BotGameState, _ engine.PlayerID) bot.BotGameState { return s }

func (pickGame) RolloutPolicy(_ bot.BotGameState, ms []bot.BotMove) bot.BotMove { return ms[0] }

func evaluatePick(t *testing.T, offer []string, played string) (MistakeSample, bool) {
	t.Helper()
	view := engine.GameState{CurrentPlayerID: "p1", Data: map[string]any{"picked": ""}}
	newAdapter := func() bot.BotAdapter { return pickGame{offer: offer} }
	cfg := bot.BotConfig{Iterations: 300, ExplorationC: 1.41}
	m, ok, err := evaluateDecision(context.Background(), newAdapter, cfg, view, "p1", map[string]any{"pick": played})
	if err != nil {
		t.Fatal(err)
	}
	return m, ok
}

func TestEvaluateDecision(t *testing.T) {
	all := []string{"draw", "lose", "win"}
	m, ok := evaluatePick(t, all, "lose")
	if !ok || m.Agree || m.Best != 1 || m.Chosen != 0 || m.Loss() != 1 || m.Moves != 3 || m.Outside {
		t.Errorf("losing move: %+v ok=%v, want best 1, chosen 0, loss 1", m, ok)
	}
	m, _ = evaluatePick(t, all, "draw")
	if m.Loss() != 0.5 {
		t.Errorf("drawing move: loss %v, want 0.5", m.Loss())
	}
	m, ok = evaluatePick(t, all, "win")
	if !ok || !m.Agree || m.Loss() != 0 || m.Best != 1 {
		t.Errorf("best move: %+v, want an agreement valued 1", m)
	}
	if _, ok := evaluatePick(t, []string{"lose"}, "lose"); ok {
		t.Error("a forced move was evaluated")
	}
	// The adapter prunes the move that was played: it is still valued.
	m, ok = evaluatePick(t, []string{"win", "draw"}, "lose")
	if !ok || !m.Outside || m.Chosen != 0 || m.Loss() != 1 {
		t.Errorf("pruned move: %+v ok=%v, want outside with loss 1", m, ok)
	}
	m, ok = evaluatePick(t, []string{"win"}, "lose")
	if !ok || !m.Outside || m.Loss() != 1 {
		t.Errorf("pruned move beside a single candidate: %+v ok=%v", m, ok)
	}
}

func TestMistakeSample_LossIsClippedAtZero(t *testing.T) {
	for _, c := range []struct {
		m    MistakeSample
		want float64
	}{
		{MistakeSample{Best: 0.7, Chosen: 0.4}, 0.3},
		{MistakeSample{Best: 0.4, Chosen: 0.45}, 0},
		{MistakeSample{Agree: true, Best: 0.6, Chosen: 0.6}, 0},
	} {
		if got := c.m.Loss(); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%+v: loss %v, want %v", c.m, got, c.want)
		}
	}
}

func TestGameSampled(t *testing.T) {
	if gameSampled(nil, 1, "g", []string{"a", "b"}, 0) {
		t.Error("sampled without a mistake config")
	}
	if !gameSampled(&MistakeConfig{}, 1, "g", []string{"a", "b"}, 0) {
		t.Error("a zero fraction means every game")
	}
	c := &MistakeConfig{GameFraction: 0.3}
	in := 0
	const deals = 2000
	for d := 0; d < deals; d++ {
		got := gameSampled(c, 7, "g", []string{"a", "b"}, d)
		if got != gameSampled(c, 7, "g", []string{"b", "a"}, d) {
			t.Fatalf("deal %d: the mirrored game was sampled differently", d)
		}
		if got {
			in++
		}
	}
	if share := float64(in) / deals; share < 0.26 || share > 0.34 {
		t.Errorf("sampled %.3f of games, want about 0.3", share)
	}
}

func TestMoveSampling(t *testing.T) {
	c := &MistakeConfig{Every: 3}
	offsets := map[int]bool{}
	for s := 0; s < 30; s++ {
		o := moveOffset(c, 1, "g", "a\x01b", "0", "0", itoa(s))
		if o < 0 || o >= 3 {
			t.Fatalf("offset %d out of range", o)
		}
		if o != moveOffset(c, 1, "g", "a\x01b", "0", "0", itoa(s)) {
			t.Fatal("offset is not deterministic")
		}
		offsets[o] = true
		n := 0
		for k := 0; k < 30; k++ {
			if moveSampled(c, o, k) {
				n++
			}
		}
		if n != 10 {
			t.Errorf("seat %d: %d of 30 decisions sampled, want 10", s, n)
		}
	}
	if len(offsets) != 3 {
		t.Errorf("offsets %v: seats should not all start at the same decision", offsets)
	}
	if !moveSampled(&MistakeConfig{}, 0, 5) || moveOffset(&MistakeConfig{Every: 1}, 1, "x") != 0 {
		t.Error("every <= 1 must sample every decision")
	}
}

func TestAnalyzeMistakes(t *testing.T) {
	res := &Result{Game: "x", Seed: 1, Model: Model{Bootstrap: 200},
		Configurations: []Configuration{{Name: "a"}, {Name: "b"}, {Name: "c"}}}
	loss := func(seat int, l float64) MistakeSample {
		if l == 0 {
			return MistakeSample{Seat: seat, Agree: true, Best: 0.5, Chosen: 0.5}
		}
		return MistakeSample{Seat: seat, Best: 0.5 + l, Chosen: 0.5}
	}
	res.Games = []GameRecord{
		{Seats: []string{"a", "b"}, Mistakes: []MistakeSample{loss(0, 0), loss(0, 0.1), loss(1, 0.4), loss(1, 0)}},
		{Seats: []string{"b", "a"}, Mistakes: []MistakeSample{loss(1, 0.2), loss(1, 0), loss(0, 0.04)}},
		// A disagreement the reference values in the bot's favour counts as 0.
		{Seats: []string{"b", "a"}, Mistakes: []MistakeSample{{Seat: 1, Best: 0.4, Chosen: 0.5}}},
	}
	index := map[string]int{"a": 0, "b": 1, "c": 2}
	analyzeMistakes(res, index)
	a := res.Mistakes[0]
	// a's losses: 0, 0.1, 0.2, 0, 0.
	if a.Samples != 5 || a.Games != 3 || a.AgreeRate != 0.4 {
		t.Errorf("a: %+v", a)
	}
	if math.Abs(a.Mean-0.06) > 1e-9 || a.Median != 0 || math.Abs(a.P90-0.16) > 1e-9 || a.Max != 0.2 {
		t.Errorf("a distribution: %+v", a)
	}
	if math.Abs(a.SignedMean-0.04) > 1e-9 {
		t.Errorf("a signed mean %v, want 0.04 (the -0.1 disagreement is not clipped)", a.SignedMean)
	}
	if a.Over[0] != 0.4 || a.Over[1] != 0.2 || a.Over[2] != 0 {
		t.Errorf("a over: %v, want [0.4 0.2 0]", a.Over)
	}
	if !(a.MeanLow <= a.Mean && a.Mean <= a.MeanHigh) {
		t.Errorf("a mean interval [%v, %v] misses %v", a.MeanLow, a.MeanHigh, a.Mean)
	}
	b := res.Mistakes[1]
	// b's losses: 0.4, 0, 0.04.
	if b.Samples != 3 || b.Games != 2 || b.Over[0] != 0.333 || b.Over[2] != 0.333 {
		t.Errorf("b: %+v", b)
	}
	if c := res.Mistakes[2]; c.Samples != 0 || c.Name != "c" {
		t.Errorf("c: %+v", c)
	}

	res.Games = []GameRecord{{Seats: []string{"a", "b"}}}
	analyzeMistakes(res, index)
	if res.Mistakes != nil {
		t.Error("a run without samples has mistake stats")
	}
}

func TestAnalyzeBehaviour(t *testing.T) {
	res := &Result{
		Configurations: []Configuration{{Name: "a"}, {Name: "b"}},
		Metrics: []Metric{
			{Name: "share", Label: "Share", Num: "x", Den: "plays", Percent: true},
			{Name: "per_game", Label: "Per game", Num: "x"},
			{Name: "never", Label: "Never", Num: "x", Den: "missing"},
		},
		Games: []GameRecord{
			{Seats: []string{"a", "b"}, Counters: []map[string]float64{{"x": 2, "plays": 4}, {"plays": 3}}},
			{Seats: []string{"b", "a"}, Counters: []map[string]float64{{"x": 1, "plays": 5}, {"x": 1, "plays": 4}}},
			// A version 1 record has no counters and is skipped.
			{Seats: []string{"a", "b"}},
		},
	}
	analyzeBehaviour(res, map[string]int{"a": 0, "b": 1})
	a, b := res.Behaviour[0], res.Behaviour[1]
	if a.Games != 2 || a.Values["share"] != 0.375 || a.Values["per_game"] != 1.5 {
		t.Errorf("a: %+v", a)
	}
	if b.Games != 2 || b.Values["share"] != 0.125 || b.Values["per_game"] != 0.5 {
		t.Errorf("b: %+v", b)
	}
	if _, ok := a.Values["never"]; ok {
		t.Error("a metric with a zero denominator has a value")
	}
}

func TestCountMove_SplitsMoverAndEverySeat(t *testing.T) {
	counters := []map[string]float64{{}, {}, {}}
	countMove(func(arena.MoveEvent) Counts {
		return Counts{Mover: map[string]float64{"plays": 1}, All: map[string]float64{"rounds": 1}}
	}, arena.MoveEvent{}, 1, counters)
	if counters[1]["plays"] != 1 || counters[0]["plays"] != 0 || counters[0]["rounds"] != 1 || counters[2]["rounds"] != 1 {
		t.Errorf("counters %v", counters)
	}
}
