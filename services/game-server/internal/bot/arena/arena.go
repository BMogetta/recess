// Package arena plays complete bot-vs-bot games in process, through the same
// engine calls the runtime makes. Tests use it to check that every move a bot
// picks is legal and to compare personality strength.
package arena

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// Options tunes a game.
type Options struct {
	// Filtered hands each bot the state its seat may see (engine.StateFilter),
	// the way the bot-runner receives it over the API. When false the bot gets
	// the full server state, the way the in-process room bot does.
	Filtered bool

	// MaxMoves aborts a game that has not ended after this many moves.
	// Zero means 2000.
	MaxMoves int

	// OnMove, when set, is called after every applied move. Benchmarks use
	// it to time decisions and to inspect the positions bots face.
	OnMove func(MoveEvent)
}

// MoveEvent describes one applied move.
type MoveEvent struct {
	Ply    int
	Player engine.PlayerID
	// Before is the full state the move was played in; View is what the
	// bot saw (Before itself unless Options.Filtered).
	Before, View engine.GameState
	Move         engine.Move
	After        engine.GameState
	// Think is how long DecideMove took.
	Think time.Duration
}

// Outcome is the end of one game.
type Outcome struct {
	Result engine.Result
	Moves  int
	// State is the last state reached: the final one, or the one the game
	// failed on.
	State engine.GameState
}

// ErrTooLong is returned when a game exceeds Options.MaxMoves.
var ErrTooLong = errors.New("arena: game did not end within the move limit")

// Play runs state to the end. bots maps every seat to the bot playing it.
// Each chosen move goes through game.ValidateMove before game.ApplyMove, so
// an illegal bot move fails the game with an error.
func Play(ctx context.Context, game engine.Game, state engine.GameState, bots map[engine.PlayerID]*bot.BotPlayer, opts Options) (Outcome, error) {
	limit := opts.MaxMoves
	if limit == 0 {
		limit = 2000
	}
	filter, _ := game.(engine.StateFilter)
	for moves := 0; ; moves++ {
		if over, res := game.IsOver(state); over {
			return Outcome{Result: res, Moves: moves, State: state}, nil
		}
		if moves >= limit {
			return Outcome{Moves: moves, State: state}, ErrTooLong
		}
		if order := engine.SimultaneousPlayers(game, state); len(order) > 0 {
			next, played, err := playPhase(ctx, game, filter, state, order, bots, moves, opts)
			if err != nil {
				return Outcome{Moves: moves + played, State: state}, err
			}
			state = next
			moves += played - 1
			continue
		}
		cur := state.CurrentPlayerID
		bp, ok := bots[cur]
		if !ok {
			return Outcome{Moves: moves, State: state}, fmt.Errorf("arena: no bot for seat %q", cur)
		}
		view := state
		if opts.Filtered && filter != nil {
			view = filter.FilterState(state, cur)
		}
		start := time.Now()
		payload, err := bp.DecideMove(ctx, view)
		think := time.Since(start)
		if err != nil {
			return Outcome{Moves: moves, State: state}, fmt.Errorf("arena: move %d: %w", moves, err)
		}
		move := engine.Move{PlayerID: cur, Payload: payload}
		if err := game.ValidateMove(state, move); err != nil {
			return Outcome{Moves: moves, State: state}, fmt.Errorf("arena: move %d: illegal %v: %w", moves, payload, err)
		}
		next, err := game.ApplyMove(state, move)
		if err != nil {
			return Outcome{Moves: moves, State: state}, fmt.Errorf("arena: move %d: apply %v: %w", moves, payload, err)
		}
		if opts.OnMove != nil {
			opts.OnMove(MoveEvent{Ply: moves, Player: cur, Before: state, View: view, Move: move, After: next, Think: think})
		}
		state = next
	}
}

// playPhase plays one simultaneous phase (engine.SimultaneousGame) the way
// the runtime does: every phase player decides against the same phase
// state, each move is validated against it, and only then are the moves
// applied in the order SimultaneousPlayers lists the players. Each bot sees
// the phase state (filtered for its seat when opts.Filtered) with
// CurrentPlayerID set to its own seat, so adapters that read the mover from
// the state (the search, the benchmark anchors) decide for that seat. It
// returns the state after the reveal and the number of moves applied.
func playPhase(ctx context.Context, game engine.Game, filter engine.StateFilter, state engine.GameState,
	order []engine.PlayerID, bots map[engine.PlayerID]*bot.BotPlayer, ply int, opts Options) (engine.GameState, int, error) {
	type decision struct {
		view  engine.GameState
		move  engine.Move
		think time.Duration
	}
	decisions := make([]decision, 0, len(order))
	for _, p := range order {
		bp, ok := bots[p]
		if !ok {
			return state, 0, fmt.Errorf("arena: no bot for seat %q", p)
		}
		view := state
		if opts.Filtered && filter != nil {
			view = filter.FilterState(state, p)
		}
		view.CurrentPlayerID = p
		start := time.Now()
		payload, err := bp.DecideMove(ctx, view)
		think := time.Since(start)
		if err != nil {
			return state, 0, fmt.Errorf("arena: move %d: %w", ply, err)
		}
		move := engine.Move{PlayerID: p, Payload: payload}
		if err := game.ValidateMove(state, move); err != nil {
			return state, 0, fmt.Errorf("arena: move %d: illegal %v: %w", ply, payload, err)
		}
		decisions = append(decisions, decision{view: view, move: move, think: think})
	}
	for i, d := range decisions {
		next, err := game.ApplyMove(state, d.move)
		if err != nil {
			return state, i, fmt.Errorf("arena: move %d: apply %v: %w", ply+i, d.move.Payload, err)
		}
		if opts.OnMove != nil {
			opts.OnMove(MoveEvent{Ply: ply + i, Player: d.move.PlayerID, Before: state, View: d.view, Move: d.move, After: next, Think: d.think})
		}
		state = next
	}
	return state, len(decisions), nil
}

// Series describes a head-to-head between two personality profiles.
type Series struct {
	Game engine.Game
	// Deal builds the starting state for one game. seed is the game's index
	// in the series, the same for both seatings of a pair, so deal luck
	// cancels out; players is in seat order.
	Deal func(seed int64, players []engine.Player) (engine.GameState, error)
	// NewAdapter returns a fresh adapter for one bot.
	NewAdapter func(profile bot.PersonalityProfile) bot.BotAdapter
	A, B       string // profile names
	// Pairs is the number of deals; each is played twice with seats swapped.
	Pairs int
	// Parallel caps concurrent games. Zero means 1.
	Parallel int
	Options  Options
}

// Score is the tally of a series.
type Score struct {
	A, B, Draws int
	// Stalls counts games cut off at Options.MaxMoves; they also count as
	// draws. Two bots can trade moves that never advance some games.
	Stalls int
	Moves  int // total moves over all games

	// Search time per profile, to compare with MaxThinkTime.
	ThinkA, ThinkB       time.Duration
	SearchesA, SearchesB int
	MaxThinkA, MaxThinkB time.Duration
}

// timer accumulates search durations; safe for concurrent use.
type timer struct {
	mu    sync.Mutex
	total time.Duration
	max   time.Duration
	n     int
}

func (t *timer) wrap(search bot.SearchFunc) bot.SearchFunc {
	return func(ctx context.Context, root bot.BotGameState, p engine.PlayerID, a bot.BotAdapter, cfg bot.BotConfig) (bot.BotMove, error) {
		start := time.Now()
		m, err := search(ctx, root, p, a, cfg)
		d := time.Since(start)
		t.mu.Lock()
		t.total += d
		t.max = max(t.max, d)
		t.n++
		t.mu.Unlock()
		return m, err
	}
}

// Run plays the series. Search runs to the full iteration budget of each
// profile: MaxThinkTime is lifted so a slow machine (or the race detector)
// measures strength, not speed.
func (s Series) Run(ctx context.Context) (Score, error) {
	cfgA, err := bot.ConfigFromProfile(s.A)
	if err != nil {
		return Score{}, err
	}
	cfgB, err := bot.ConfigFromProfile(s.B)
	if err != nil {
		return Score{}, err
	}
	const unbounded = 24 * time.Hour
	cfgA.MaxThinkTime, cfgB.MaxThinkTime = unbounded, unbounded

	type result struct {
		winA, winB bool
		stalled    bool
		moves      int
		err        error
	}
	tA, tB := &timer{}, &timer{}
	games := 2 * s.Pairs
	jobs := make(chan int)
	results := make(chan result, games)
	workers := max(s.Parallel, 1)
	for w := 0; w < workers; w++ {
		go func() {
			for g := range jobs {
				a := bot.NewBotPlayer(s.Game.ID(), s.NewAdapter(cfgA.Personality), cfgA, tA.wrap(mcts.Search))
				b := bot.NewBotPlayer(s.Game.ID(), s.NewAdapter(cfgB.Personality), cfgB, tB.wrap(mcts.Search))
				idA, idB := engine.PlayerID(a.ID.String()), engine.PlayerID(b.ID.String())
				players := []engine.Player{{ID: idA, Username: "a"}, {ID: idB, Username: "b"}}
				if g%2 == 1 {
					players[0], players[1] = players[1], players[0]
				}
				state, err := s.Deal(int64(g/2+1), players)
				if err != nil {
					results <- result{err: err}
					continue
				}
				out, err := Play(ctx, s.Game, state, map[engine.PlayerID]*bot.BotPlayer{idA: a, idB: b}, s.Options)
				r := result{moves: out.Moves, err: err}
				if errors.Is(err, ErrTooLong) {
					r.err, r.stalled = nil, true
				}
				if w := out.Result.WinnerID; r.err == nil && w != nil {
					r.winA, r.winB = *w == idA, *w == idB
				}
				results <- r
			}
		}()
	}
	go func() {
		for g := 0; g < games; g++ {
			jobs <- g
		}
		close(jobs)
	}()

	var sc Score
	var firstErr error
	for i := 0; i < games; i++ {
		r := <-results
		switch {
		case r.err != nil:
			if firstErr == nil {
				firstErr = r.err
			}
		case r.winA:
			sc.A++
		case r.winB:
			sc.B++
		default:
			sc.Draws++
			if r.stalled {
				sc.Stalls++
			}
		}
		sc.Moves += r.moves
	}
	sc.ThinkA, sc.SearchesA, sc.MaxThinkA = tA.total, tA.n, tA.max
	sc.ThinkB, sc.SearchesB, sc.MaxThinkB = tB.total, tB.n, tB.max
	return sc, firstErr
}
