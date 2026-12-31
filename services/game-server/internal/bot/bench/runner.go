package bench

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// unboundedThink replaces MaxThinkTime so a slow machine measures the same
// strength as a fast one.
const unboundedThink = 24 * time.Hour

// GameRecord is the raw result of one game, enough to recompute any
// statistic later.
type GameRecord struct {
	// Seats holds the configuration name playing each seat; seat 0 moves
	// first.
	Seats []string `json:"seats"`
	// Deal is the deal index; both games of a mirrored pair share it.
	Deal int `json:"deal"`
	// Mirror is 1 for the second game of a pair, seats swapped.
	Mirror int `json:"mirror,omitempty"`
	// Winner is the winning seat, or -1 for a draw (head-to-head only).
	Winner  int  `json:"winner"`
	Stalled bool `json:"stalled,omitempty"`
	Moves   int  `json:"moves"`
	// Cooperative games only.
	Outcome   string `json:"outcome,omitempty"`
	TeamScore int    `json:"team_score,omitempty"`
	MaxScore  int    `json:"max_score,omitempty"`
	// Per seat: total decision time and number of decisions. Timing
	// depends on the machine; nothing else in a record does.
	ThinkMS   []float64 `json:"think_ms"`
	Decisions []int     `json:"decisions"`
	// Mistakes are the decisions the mistake analysis evaluated, and
	// EvalMS the time it spent on this game (machine dependent).
	Mistakes []MistakeSample `json:"mistakes,omitempty"`
	EvalMS   float64         `json:"eval_ms,omitempty"`
	// Counters holds the behaviour counters per seat.
	Counters []map[string]float64 `json:"counters,omitempty"`
}

// Observer receives every move of every game, for analyses that need more
// than outcomes (mistake size, per-game behaviour metrics). It is called
// from the worker goroutines, concurrently across games, so it must be safe
// for concurrent use; job identifies the game in schedule order.
type Observer func(job int, seats []string, ev arena.MoveEvent)

// Runner plays a resolved run.
type Runner struct {
	Game           Game
	Config         Config
	Configurations []Configuration
	// Workers caps concurrent games; zero means 1. It never changes results.
	Workers int
	// Progress, when set, is called after each finished game.
	Progress func(done, total int)
	// Observe, when set, sees every move.
	Observe Observer
}

// Job is one scheduled game: the configuration index per seat.
type Job struct {
	Seats  []int
	Deal   int
	Mirror int
}

// Schedule lists a run's games in a fixed order. Head-to-head: every pair of
// configurations plays every deal twice, seats swapped; with a panel (the
// indices of the configurations every other one plays), only the pairs
// with at least one panel member. A game for more than two players seats a
// pair at a table of tableSize, the two configurations alternating from
// seat 0, and the mirror game swaps them, so over the two games each
// configuration holds every seat equally often. Cooperative: every
// configuration plays every deal at a table of tableSize copies of itself.
func Schedule(n, deals int, cooperative bool, tableSize int, panel ...int) []Job {
	var jobs []Job
	if cooperative {
		for c := 0; c < n; c++ {
			for d := 0; d < deals; d++ {
				seats := make([]int, tableSize)
				for s := range seats {
					seats[s] = c
				}
				jobs = append(jobs, Job{Seats: seats, Deal: d})
			}
		}
		return jobs
	}
	inPanel := make(map[int]bool, len(panel))
	for _, p := range panel {
		inPanel[p] = true
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if len(panel) > 0 && !inPanel[i] && !inPanel[j] {
				continue
			}
			for d := 0; d < deals; d++ {
				jobs = append(jobs, Job{Seats: alternate(i, j, tableSize), Deal: d}, Job{Seats: alternate(j, i, tableSize), Deal: d, Mirror: 1})
			}
		}
	}
	return jobs
}

// Jobs returns the run's schedule.
func (r Runner) Jobs() []Job {
	return Schedule(len(r.Configurations), r.Config.Deals, r.Game.Cooperative, r.TableSize(),
		PanelIndices(r.Configurations, r.Config.Panel)...)
}

// alternate seats configurations a and b in turn over size seats (at least
// two), a first.
func alternate(a, b, size int) []int {
	seats := make([]int, max(size, 2))
	for s := range seats {
		seats[s] = a
		if s%2 == 1 {
			seats[s] = b
		}
	}
	return seats
}

// TableSize returns the seat count of the run's tables: two for a
// head-to-head game, or the game's minimum when it needs more.
func (r Runner) TableSize() int {
	if !r.Game.Cooperative {
		return max(2, r.Game.Game.MinPlayers())
	}
	if r.Config.TableSize > 0 {
		return r.Config.TableSize
	}
	return max(r.Game.TableSize, r.Game.Game.MinPlayers())
}

// Settings returns the game's default settings with the config's overrides.
func (r Runner) Settings() map[string]string {
	out := map[string]string{}
	for k, v := range r.Game.Settings {
		out[k] = v
	}
	for k, v := range r.Config.Settings {
		out[k] = v
	}
	return out
}

// Run plays every scheduled game and returns the records in schedule order.
// Each game's deal and bot seeds derive from the run seed and the game's
// identity only, so the records are the same for any worker count. The
// first failed game (an illegal move, a bot error) aborts the run.
func (r Runner) Run(ctx context.Context) ([]GameRecord, error) {
	table := r.TableSize()
	if table < r.Game.Game.MinPlayers() || table > r.Game.Game.MaxPlayers() {
		return nil, fmt.Errorf("bench: %s seats %d to %d players, not %d",
			r.Game.Game.ID(), r.Game.Game.MinPlayers(), r.Game.Game.MaxPlayers(), table)
	}
	jobs := r.Jobs()
	records := make([]GameRecord, len(jobs))
	settings := r.Settings()
	var ref *reference
	if mc := r.Config.Mistakes; mc != nil {
		cfg, values, err := mc.validate(r.Game)
		if err != nil {
			return nil, err
		}
		ref = &reference{cfg: cfg, values: values}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu       sync.Mutex
		firstErr error
		done     int
	)
	next := make(chan int)
	var wg sync.WaitGroup
	for range max(r.Workers, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				rec, err := r.play(ctx, i, jobs[i], settings, ref)
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = fmt.Errorf("bench: game %d (%s, deal %d): %w", i, strings.Join(rec.Seats, " vs "), jobs[i].Deal, err)
					cancel()
				}
				records[i] = rec
				done++
				if r.Progress != nil {
					r.Progress(done, len(jobs))
				}
				mu.Unlock()
			}
		}()
	}
	for i := range jobs {
		if ctx.Err() != nil {
			break
		}
		next <- i
	}
	close(next)
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

// seatID is the player ID of a seat. It is fixed so that states, and any
// order derived from player IDs, are the same in every run.
func seatID(seat int) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("botbench-seat-"+itoa(seat)))
}

// reference is the resolved evaluator of the mistake analysis.
type reference struct {
	cfg    bot.BotConfig
	values Values
}

func (r Runner) play(ctx context.Context, idx int, j Job, settings map[string]string, ref *reference) (GameRecord, error) {
	gameID := r.Game.Game.ID()
	names := make([]string, len(j.Seats))
	for s, c := range j.Seats {
		names[s] = r.Configurations[c].Name
	}
	rec := GameRecord{Seats: names, Deal: j.Deal, Mirror: j.Mirror, Winner: -1,
		ThinkMS: make([]float64, len(names)), Decisions: make([]int, len(names))}

	players := make([]engine.Player, len(names))
	bots := make(map[engine.PlayerID]*bot.BotPlayer, len(names))
	seatOf := make(map[engine.PlayerID]int, len(names))
	for s, c := range j.Seats {
		id := seatID(s)
		pid := engine.PlayerID(id.String())
		players[s] = engine.Player{ID: pid, Username: "seat-" + itoa(s)}
		seed := DeriveSeed(r.Config.Seed, "bot", gameID, strings.Join(names, "\x01"), itoa(j.Deal), itoa(j.Mirror), itoa(s))
		bp, err := r.newBot(id, r.Configurations[c], seed)
		if err != nil {
			return rec, err
		}
		bots[pid] = bp
		seatOf[pid] = s
	}

	// Games draw their own seeds from [0, 2^31); deals stay in that range.
	dealSeed := DeriveSeed(r.Config.Seed, "deal", gameID, itoa(j.Deal)) & (1<<31 - 1)
	state, err := r.Game.Deal(dealSeed, players, settings)
	if err != nil {
		return rec, fmt.Errorf("deal: %w", err)
	}
	if r.Game.Count != nil {
		rec.Counters = make([]map[string]float64, len(names))
		for s := range rec.Counters {
			rec.Counters[s] = map[string]float64{}
		}
	}
	gameKey := []string{gameID, strings.Join(names, "\x01"), itoa(j.Deal), itoa(j.Mirror)}
	evaluate := ref != nil && gameSampled(r.Config.Mistakes, r.Config.Seed, gameID, names, j.Deal)
	offsets := make([]int, len(names))
	for s := range offsets {
		offsets[s] = moveOffset(r.Config.Mistakes, r.Config.Seed, append(gameKey, itoa(s))...)
	}
	var evalErr error
	opts := arena.Options{
		Filtered: r.Game.Filtered,
		MaxMoves: r.Game.MaxMoves,
		OnMove: func(ev arena.MoveEvent) {
			s := seatOf[ev.Player]
			k := rec.Decisions[s]
			rec.ThinkMS[s] += float64(ev.Think.Microseconds()) / 1000
			rec.Decisions[s]++
			if rec.Counters != nil {
				countMove(r.Game.Count, ev, s, rec.Counters)
			}
			if evaluate && evalErr == nil && moveSampled(r.Config.Mistakes, offsets[s], k) {
				start := time.Now()
				seed := DeriveSeed(r.Config.Seed, append([]string{"mistake-eval"}, append(gameKey, itoa(s), itoa(ev.Ply))...)...)
				newAdapter := func() bot.BotAdapter { return r.Game.NewAdapter(ref.cfg, ref.values, seed) }
				m, ok, err := evaluateDecision(ctx, newAdapter, ref.cfg, ev.View, ev.Player, ev.Move.Payload)
				switch {
				case err != nil:
					evalErr = fmt.Errorf("ply %d: %w", ev.Ply, err)
				case ok:
					m.Seat, m.Ply = s, ev.Ply
					rec.Mistakes = append(rec.Mistakes, m)
				}
				rec.EvalMS += float64(time.Since(start).Microseconds()) / 1000
			}
			if r.Observe != nil {
				r.Observe(idx, names, ev)
			}
		},
	}
	out, err := arena.Play(ctx, r.Game.Game, state, bots, opts)
	rec.Moves = out.Moves
	if errors.Is(err, arena.ErrTooLong) {
		rec.Stalled, err = true, nil
	}
	if err == nil {
		err = evalErr
	}
	if err != nil {
		return rec, err
	}
	if w := out.Result.WinnerID; w != nil {
		rec.Winner = seatOf[*w]
	}
	if t := out.Result.Team; t != nil {
		rec.Outcome, rec.TeamScore, rec.MaxScore = string(t.Outcome), t.Score, t.MaxScore
	}
	return rec, nil
}

func (r Runner) newBot(id uuid.UUID, c Configuration, seed int64) (*bot.BotPlayer, error) {
	gameID := r.Game.Game.ID()
	if c.Kind == KindBot {
		cfg, err := BotConfig(r.Game, c.Profile, c.Params)
		if err != nil {
			return nil, err
		}
		return &bot.BotPlayer{ID: id, GameID: gameID, Adapter: r.Game.NewAdapter(cfg, c.Params, seed), Config: cfg, Search: mcts.Search}, nil
	}
	cfg := bot.BotConfig{MaxThinkTime: unboundedThink}
	adapter := searchOnly{r.Game.NewAdapter(cfg, nil, seed)}
	rng := rand.New(rand.NewSource(DeriveSeed(seed, "anchor")))
	var search bot.SearchFunc
	switch c.Kind {
	case KindRandom:
		search = randomSearch(rng)
	case KindGreedy:
		search = greedySearch(rng)
	default:
		return nil, fmt.Errorf("bench: unknown configuration kind %q", c.Kind)
	}
	return &bot.BotPlayer{ID: id, GameID: gameID, Adapter: adapter, Config: cfg, Search: search}, nil
}
