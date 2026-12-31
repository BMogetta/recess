package mcts_test

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand"
	"strconv"
	"sync"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// ---------------------------------------------------------------------------
// Hash game: two players alternate for a fixed number of plies, choosing one
// of width moves each time; the result is a fixed hash of the whole move
// sequence, biased by the first move. It has no meaning, only a wide tree
// whose values differ, and with a seeded adapter the search replays
// identically, which is what the final-choice tests need.
// ---------------------------------------------------------------------------

const (
	hashWidth = 6
	hashDepth = 4
)

type hashState struct {
	salt string
	path []int
}

func (s *hashState) Clone() bot.BotGameState {
	return &hashState{salt: s.salt, path: append([]int(nil), s.path...)}
}

func (s *hashState) EngineState() engine.GameState {
	cur := playerA
	if len(s.path)%2 == 1 {
		cur = playerB
	}
	return engine.GameState{CurrentPlayerID: cur, Data: map[string]any{"salt": s.salt, "plies": len(s.path)}}
}

type hashAdapter struct {
	mu  sync.Mutex
	rng *rand.Rand
	// styles, when set, makes the adapter a bot.Styler: the style of a root
	// move is styles[move index].
	styles []bot.MoveStyle
	// draws counts Float64 calls: the final choice's random draws.
	draws int
}

func newHashAdapter(seed int64) *hashAdapter {
	return &hashAdapter{rng: rand.New(rand.NewSource(seed))}
}

func hashMove(i int) bot.BotMove { return bot.BotMove(`{"m":` + strconv.Itoa(i) + `}`) }

func moveIndex(m bot.BotMove) int {
	var i int
	_, _ = fmt.Sscanf(string(m), `{"m":%d}`, &i)
	return i
}

func (a *hashAdapter) ValidMoves(s bot.BotGameState) []bot.BotMove {
	if a.IsTerminal(s) {
		return nil
	}
	out := make([]bot.BotMove, hashWidth)
	for i := range out {
		out[i] = hashMove(i)
	}
	return out
}

func (a *hashAdapter) ApplyMove(s bot.BotGameState, m bot.BotMove) bot.BotGameState {
	hs := s.(*hashState)
	return &hashState{salt: hs.salt, path: append(append([]int(nil), hs.path...), moveIndex(m))}
}

func (a *hashAdapter) IsTerminal(s bot.BotGameState) bool {
	return len(s.(*hashState).path) >= hashDepth
}

// Result: playerA wins with a probability that depends on the first move,
// decided by the hash of the full path.
func (a *hashAdapter) Result(s bot.BotGameState, playerID engine.PlayerID) float64 {
	hs := s.(*hashState)
	h := fnv.New64a()
	_, _ = fmt.Fprint(h, hs.salt, hs.path)
	bias := 0.3 + 0.08*float64(hs.path[0])
	winA := float64(h.Sum64()%1000)/1000 < bias
	if winA == (playerID == playerA) {
		return 1
	}
	return 0
}

func (a *hashAdapter) CurrentPlayer(s bot.BotGameState) engine.PlayerID {
	return s.EngineState().CurrentPlayerID
}

func (a *hashAdapter) Determinize(s bot.BotGameState, _ engine.PlayerID) bot.BotGameState { return s }

func (a *hashAdapter) RolloutPolicy(_ bot.BotGameState, moves []bot.BotMove) bot.BotMove {
	a.mu.Lock()
	defer a.mu.Unlock()
	return moves[a.rng.Intn(len(moves))]
}

func (a *hashAdapter) Float64() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.draws++
	return a.rng.Float64()
}

// stylerAdapter adds bot.Styler to hashAdapter.
type stylerAdapter struct{ *hashAdapter }

func (a stylerAdapter) MoveStyles(_ bot.BotGameState, moves []bot.BotMove) []bot.MoveStyle {
	out := make([]bot.MoveStyle, len(moves))
	for i, m := range moves {
		out[i] = a.styles[moveIndex(m)]
	}
	return out
}

func hashCfg(iterations int) bot.BotConfig {
	return bot.BotConfig{Iterations: iterations, Determinizations: 1, ExplorationC: 1.41}
}

func search(t *testing.T, a bot.BotAdapter, salt string, cfg bot.BotConfig) bot.BotMove {
	t.Helper()
	m, err := mcts.Search(context.Background(), &hashState{salt: salt}, playerA, a, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Temperature 0 without style plays exactly the move the search always
// played: the most visited root child, first in ValidMoves order on a tie
// (Evaluate's first entry). Personality weights, a style margin on an
// adapter without Styler, or a Styler with margin 0, change nothing, and no
// random number is drawn (a draw would shift every later move of a seeded
// bot).
func TestSearch_TemperatureZeroIsRobustChild(t *testing.T) {
	styles := make([]bot.MoveStyle, hashWidth)
	for i := range styles {
		styles[i] = bot.MoveStyle{Attack: float64(i) / hashWidth, Risk: 1 - float64(i)/hashWidth}
	}
	for seed := int64(1); seed <= 40; seed++ {
		salt := strconv.FormatInt(seed, 10)
		cfg := hashCfg(60 + int(seed)*7)
		st, err := mcts.Evaluate(context.Background(), &hashState{salt: salt}, playerA, newHashAdapter(seed), cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := st[0].Move

		plain := cfg
		plain.Personality = bot.PersonalityProfile{Aggressiveness: 0.9, RiskAversion: 0.1}
		noStyler := plain
		noStyler.Personality.StyleMargin = 0.2
		for _, c := range []struct {
			name   string
			styled bool
			cfg    bot.BotConfig
		}{
			{"default", false, cfg},
			{"weights", false, plain},
			{"margin, no style", false, noStyler},
			{"styler, margin 0", true, plain},
		} {
			h := newHashAdapter(seed)
			var a bot.BotAdapter = h
			if c.styled {
				h.styles = styles
				a = stylerAdapter{h}
			}
			if got := search(t, a, salt, c.cfg); got != want {
				t.Errorf("seed %d, %s: played %s, want the robust child %s", seed, c.name, got, want)
			}
			if h.draws != 0 {
				t.Errorf("seed %d, %s: drew %d random numbers at temperature 0", seed, c.name, h.draws)
			}
		}
	}
}

// Sampling draws from the adapter's random source, so a seeded bot with a
// temperature replays the same move, and the temperature makes it stray.
func TestSearch_TemperatureSeededAndStrays(t *testing.T) {
	cfg := hashCfg(200)
	cfg.Personality.Temperature = 0.3
	differ := 0
	for seed := int64(1); seed <= 40; seed++ {
		salt := strconv.FormatInt(seed, 10)
		a := search(t, newHashAdapter(seed), salt, cfg)
		if b := search(t, newHashAdapter(seed), salt, cfg); a != b {
			t.Fatalf("seed %d: the same seed played %s and then %s", seed, a, b)
		}
		if a != search(t, newHashAdapter(seed), salt, hashCfg(200)) {
			differ++
		}
	}
	if differ == 0 {
		t.Error("temperature 0.3 never played a move other than the best one in 40 searches")
	}
}

// With a style margin the Styler's signals pull the choice toward the
// personality's favourite near-best moves.
func TestSearch_StyleFollowsPersonality(t *testing.T) {
	styles := make([]bot.MoveStyle, hashWidth)
	for i := range styles {
		styles[i] = bot.MoveStyle{Attack: float64(i % 2)}
	}
	attacks := map[string]int{}
	for _, p := range []struct {
		name string
		aggr float64
	}{{"aggressive", 1}, {"passive", 0}} {
		for seed := int64(1); seed <= 40; seed++ {
			cfg := hashCfg(300)
			cfg.Personality = bot.PersonalityProfile{Aggressiveness: p.aggr, RiskAversion: 0.5, StyleMargin: 0.1}
			a := stylerAdapter{newHashAdapter(seed)}
			a.styles = styles
			if moveIndex(search(t, a, strconv.FormatInt(seed, 10), cfg))%2 == 1 {
				attacks[p.name]++
			}
		}
	}
	if attacks["aggressive"] <= attacks["passive"]+10 {
		t.Errorf("attacking moves: aggressive %d, passive %d of 40; want a clear gap", attacks["aggressive"], attacks["passive"])
	}
}

// Tilt at sensitivity 0 changes nothing: with a history of falling
// estimates fed to it, the search plays exactly what it plays without a
// tilt and, at temperature 0, draws no random number.
func TestSearch_TiltSensitivityZeroIsNoTilt(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		salt := strconv.FormatInt(seed, 10)
		for _, temp := range []float64{0, 0.2} {
			cfg := hashCfg(80 + int(seed)*5)
			cfg.Personality.Temperature = temp
			want := search(t, newHashAdapter(seed), salt, cfg)

			tilted := cfg
			tilted.Tilt = &bot.Tilt{}
			tilted.Tilt.Observe(1, 1) // a baseline the search's estimate falls from
			h := newHashAdapter(seed)
			if got := search(t, h, salt, tilted); got != want {
				t.Errorf("seed %d, temperature %v: played %s with sensitivity 0, want %s", seed, temp, got, want)
			}
			if temp == 0 && h.draws != 0 {
				t.Errorf("seed %d: drew %d random numbers at sensitivity 0", seed, h.draws)
			}
		}
	}
}

// The search feeds its estimate to the tilt before choosing: a bot whose
// estimate fell since its last decision samples its move even at
// temperature 0, within the cap.
func TestSearch_TiltWarmsTheChoice(t *testing.T) {
	cfg := hashCfg(200)
	cfg.Personality.TiltSensitivity = 1
	cfg.Tilt = &bot.Tilt{}
	cfg.Tilt.Observe(1, 1)
	h := newHashAdapter(7)
	search(t, h, "7", cfg)
	if cfg.Tilt.Level() == 0 {
		t.Fatal("a search whose estimate fell from 1 left the tilt calm")
	}
	if got := cfg.MoveTemperature(); got <= 0 || got > bot.TiltMaxTemperature {
		t.Fatalf("move temperature %v, want in (0, %v]", got, bot.TiltMaxTemperature)
	}
	if h.draws != 1 {
		t.Fatalf("drew %d random numbers, want the one draw of a sampled choice", h.draws)
	}
}
