// Package sim runs the rating and matchmaking simulation behind
// cmd/simulate: a pool of players with a hidden true skill is matched by
// the matchmaker, outcomes are drawn from that skill plus noise, and the
// report measures how closely the Elo engine recovers it.
package sim

import (
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/recess/shared/domain/matchmaking"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/platform/mathutil"
)

// Config holds the simulation parameters.
type Config struct {
	NumPlayers      int
	TrueSkillMean   float64
	TrueSkillStdDev float64
	NumMatches      int
	PlayersPerTeam  int
	TeamsPerMatch   int
	NoiseFactor     float64
	Seed            int64
	Verbose         bool
}

// DefaultConfig returns the parameters the command runs with when no flag
// is given.
func DefaultConfig() Config {
	return Config{
		NumPlayers:      200,
		TrueSkillMean:   1500,
		TrueSkillStdDev: 300,
		NumMatches:      10000,
		PlayersPerTeam:  1,
		TeamsPerMatch:   2,
		NoiseFactor:     150,
		Seed:            0,
	}
}

// ParseFlags parses the command line arguments (without the program name)
// over DefaultConfig. Parse errors and the -h usage go to output; -h
// returns flag.ErrHelp.
func ParseFlags(args []string, output io.Writer) (Config, error) {
	cfg := DefaultConfig()
	fs := flag.NewFlagSet("simulate", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.IntVar(&cfg.NumPlayers, "players", cfg.NumPlayers, "number of simulated players")
	fs.IntVar(&cfg.NumMatches, "matches", cfg.NumMatches, "number of matches to simulate")
	fs.IntVar(&cfg.PlayersPerTeam, "team-size", cfg.PlayersPerTeam, "players per team")
	fs.IntVar(&cfg.TeamsPerMatch, "teams", cfg.TeamsPerMatch, "teams per match")
	fs.Float64Var(&cfg.NoiseFactor, "noise", cfg.NoiseFactor, "per-game performance noise σ")
	fs.Int64Var(&cfg.Seed, "seed", cfg.Seed, "RNG seed (0 = random)")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "print convergence progress every 500 matches")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Main prints the run header, runs the simulation and prints its report to
// out. now is the clock (time.Now outside tests).
func Main(cfg Config, out io.Writer, now func() time.Time) {
	_, _ = fmt.Fprintln(out, "Starting simulation...")
	_, _ = fmt.Fprintf(out, "Mode: %dv%d", cfg.PlayersPerTeam, cfg.PlayersPerTeam)
	if cfg.TeamsPerMatch > 2 {
		_, _ = fmt.Fprintf(out, " x%d teams", cfg.TeamsPerMatch)
	}
	_, _ = fmt.Fprintf(out, " | %d players | %d matches | noise=%.0f\n\n",
		cfg.NumPlayers, cfg.NumMatches, cfg.NoiseFactor)

	_, _ = fmt.Fprintln(out, Run(cfg, out, now))
}

// simPlayer wraps a rating.Player with its hidden true skill.
// The simulation uses trueSkill as a ground-truth oracle to measure how
// accurately the Elo engine recovers each player's real ability.
type simPlayer struct {
	player    *rating.Player
	trueSkill float64
}

// Report is the outcome of a simulation.
type Report struct {
	Config            Config
	MatchesPlayed     int
	AvgMMRError       float64
	MedianMMRError    float64
	MaxMMRError       float64
	RatingStdDev      float64
	ConvergenceByGame []float64 // sampled every 100 matches
	WinRateByQuartile [4]float64
	AvgMatchQuality   float64
	Elapsed           time.Duration
}

func (r *Report) String() string {
	var sb strings.Builder
	sb.WriteString("=== Simulation Report ===\n")
	fmt.Fprintf(&sb, "Players: %d | Matches: %d | Mode: %dv%d",
		r.Config.NumPlayers, r.MatchesPlayed,
		r.Config.PlayersPerTeam, r.Config.PlayersPerTeam)
	if r.Config.TeamsPerMatch > 2 {
		fmt.Fprintf(&sb, " x%d teams", r.Config.TeamsPerMatch)
	}
	fmt.Fprintf(&sb, "\nNoise factor: %.0f\n", r.Config.NoiseFactor)
	fmt.Fprintf(&sb, "Elapsed: %s\n\n", r.Elapsed.Round(time.Millisecond))

	fmt.Fprintf(&sb, "MMR Error  — avg: %.1f  median: %.1f  max: %.1f\n",
		r.AvgMMRError, r.MedianMMRError, r.MaxMMRError)
	fmt.Fprintf(&sb, "Rating σ   — %.1f  (true skill σ = %.1f)\n",
		r.RatingStdDev, r.Config.TrueSkillStdDev)
	fmt.Fprintf(&sb, "Match quality avg: %.3f\n", r.AvgMatchQuality)
	fmt.Fprintf(&sb,
		"Win-rate by true-skill quartile: Q1=%.2f  Q2=%.2f  Q3=%.2f  Q4=%.2f\n",
		r.WinRateByQuartile[0], r.WinRateByQuartile[1],
		r.WinRateByQuartile[2], r.WinRateByQuartile[3])

	if len(r.ConvergenceByGame) > 0 {
		sb.WriteString("Convergence (avg MMR error every 100 matches):\n")
		for i, v := range r.ConvergenceByGame {
			fmt.Fprintf(&sb, "  %5d matches: %.1f\n", (i+1)*100, v)
		}
	}
	return sb.String()
}

// Run plays cfg.NumMatches matches and returns the report. Verbose progress
// goes to progress. now is the clock for queue join times, matching and the
// elapsed time: with a fixed clock and a non-zero seed a run is
// reproducible.
func Run(cfg Config, progress io.Writer, now func() time.Time) *Report {
	start := now()

	seed := cfg.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	rng := rand.New(rand.NewSource(seed))

	// Build player pool with normally-distributed true skill.
	pool := make([]*simPlayer, cfg.NumPlayers)
	for i := 0; i < cfg.NumPlayers; i++ {
		trueSkill := cfg.TrueSkillMean + rng.NormFloat64()*cfg.TrueSkillStdDev
		p := rating.NewPlayer(fmt.Sprintf("p%04d", i))
		pool[i] = &simPlayer{player: p, trueSkill: trueSkill}
	}

	engine := rating.NewDefaultEngine()
	mmCfg := matchmaking.QueueConfig{
		PlayersPerTeam:  cfg.PlayersPerTeam,
		TeamsPerMatch:   cfg.TeamsPerMatch,
		BaseSpread:      500, // relaxed for simulation throughput
		SpreadPerSecond: 10,
		MinQuality:      0, // accept all matches in simulation
	}
	mm := matchmaking.NewMatchmaker(mmCfg)

	totalPerMatch := cfg.PlayersPerTeam * cfg.TeamsPerMatch

	// Assign each player to a true-skill quartile for win-rate tracking.
	quartileMap := buildQuartileMap(pool)
	var quartileWins [4]int
	var quartileGames [4]int

	matchesPlayed := 0
	var convergence []float64
	var totalQuality float64

	for matchesPlayed < cfg.NumMatches {
		// Enqueue a random subset: enough candidates for several matches.
		perm := rng.Perm(len(pool))
		enqueued := 0
		for _, idx := range perm {
			mm.EnqueueAt(pool[idx].player, now())
			enqueued++
			if enqueued >= totalPerMatch*3 {
				break
			}
		}

		matches := mm.FindMatches(now())
		for _, m := range matches {
			if matchesPlayed >= cfg.NumMatches {
				break
			}

			// Resolve outcome: each player's performance = trueSkill + noise.
			teamPerf := make([]float64, len(m.Teams))
			for ti, team := range m.Teams {
				perf := 0.0
				for _, p := range team {
					sp := findSim(pool, p.ID)
					perf += sp.trueSkill + rng.NormFloat64()*cfg.NoiseFactor
				}
				teamPerf[ti] = perf / float64(len(team))
			}

			// Higher performance → lower (better) rank.
			ranks := rankFromPerformance(teamPerf)

			placements := make([]rating.Placement, len(m.Teams))
			for ti, team := range m.Teams {
				t := &rating.Team{Players: team}
				placements[ti] = rating.Placement{Team: t, Rank: ranks[ti]}
			}

			result := &rating.MatchResult{Placements: placements}
			if _, err := engine.ProcessMatch(result); err != nil {
				continue
			}

			totalQuality += m.Quality
			matchesPlayed++

			// Track per-quartile win counts (rank 1 = win).
			for ti, team := range m.Teams {
				for _, p := range team {
					q := quartileMap[p.ID]
					quartileGames[q]++
					if ranks[ti] == 1 {
						quartileWins[q]++
					}
				}
			}

			// Sample convergence every 100 matches.
			if matchesPlayed%100 == 0 {
				convergence = append(convergence, avgError(pool))
			}

			if cfg.Verbose && matchesPlayed%500 == 0 {
				_, _ = fmt.Fprintf(progress, "[%d/%d] avg error = %.1f\n",
					matchesPlayed, cfg.NumMatches, avgError(pool))
			}
		}
	}

	// Compile final statistics.
	errs := make([]float64, len(pool))
	mmrs := make([]float64, len(pool))
	for i, sp := range pool {
		errs[i] = math.Abs(sp.player.MMR - sp.trueSkill)
		mmrs[i] = sp.player.MMR
	}
	sort.Float64s(errs)

	var qWinRates [4]float64
	for q := 0; q < 4; q++ {
		if quartileGames[q] > 0 {
			qWinRates[q] = float64(quartileWins[q]) / float64(quartileGames[q])
		}
	}

	return &Report{
		Config:            cfg,
		MatchesPlayed:     matchesPlayed,
		AvgMMRError:       mathutil.Mean(errs),
		MedianMMRError:    errs[len(errs)/2],
		MaxMMRError:       errs[len(errs)-1],
		RatingStdDev:      math.Sqrt(mathutil.Variance(mmrs)),
		ConvergenceByGame: convergence,
		WinRateByQuartile: qWinRates,
		AvgMatchQuality:   totalQuality / float64(matchesPlayed),
		Elapsed:           now().Sub(start),
	}
}

// buildQuartileMap assigns each player to a true-skill quartile (0..3).
// Q0 = weakest 25%, Q3 = strongest 25%.
func buildQuartileMap(pool []*simPlayer) map[string]int {
	sorted := make([]*simPlayer, len(pool))
	copy(sorted, pool)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].trueSkill < sorted[j].trueSkill
	})
	m := make(map[string]int, len(pool))
	qSize := len(sorted) / 4
	for i, sp := range sorted {
		q := i / qSize
		if q > 3 {
			q = 3
		}
		m[sp.player.ID] = q
	}
	return m
}

// findSim looks up a simPlayer by player ID.
func findSim(pool []*simPlayer, id string) *simPlayer {
	for _, sp := range pool {
		if sp.player.ID == id {
			return sp
		}
	}
	return nil
}

// avgError returns the mean absolute difference between MMR and true skill
// across all players in the pool.
func avgError(pool []*simPlayer) float64 {
	sum := 0.0
	for _, sp := range pool {
		sum += math.Abs(sp.player.MMR - sp.trueSkill)
	}
	return sum / float64(len(pool))
}

// rankFromPerformance converts a slice of performance scores into 1-based
// ranks. Higher performance → rank 1 (first place).
func rankFromPerformance(perf []float64) []int {
	type kv struct {
		idx  int
		perf float64
	}
	sorted := make([]kv, len(perf))
	for i, p := range perf {
		sorted[i] = kv{idx: i, perf: p}
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].perf > sorted[j].perf // descending: higher = better
	})
	ranks := make([]int, len(perf))
	for rank, s := range sorted {
		ranks[s.idx] = rank + 1
	}
	return ranks
}
