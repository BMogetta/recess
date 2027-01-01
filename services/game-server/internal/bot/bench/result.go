package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/recess/game-server/internal/bot/bench/stats"
)

// SchemaVersion is the version of the results file. Bump it when a field
// is added, changes meaning or is removed, and keep the report able to read
// every committed version.
//
// Version 2 added the mistake analysis (mistake_config, mistakes, and per
// game mistakes and eval_ms) and the behaviour metrics (metrics, behaviour,
// and per game counters). Version 1 files have none of them and read as
// runs without either analysis.
const SchemaVersion = 2

// Rating model constants. They are recorded in every result; changing one
// makes ratings incomparable with earlier runs.
const (
	PriorGames = 1.0
	CILevel    = 0.95
)

// Result is a run's results file.
type Result struct {
	SchemaVersion int       `json:"schema_version"`
	Game          string    `json:"game"`
	StartedAt     time.Time `json:"started_at"`
	Commit        string    `json:"commit"`
	Dirty         bool      `json:"dirty,omitempty"`
	GoVersion     string    `json:"go_version"`
	Seed          int64     `json:"seed"`
	Deals         int       `json:"deals"`
	TableSize     int       `json:"table_size"`
	// Panel lists the configurations every other one played, when the
	// run did not play every pair (see Config.Panel).
	Panel           []string          `json:"panel,omitempty"`
	Settings        map[string]string `json:"settings,omitempty"`
	Workers         int               `json:"workers"`
	DurationSeconds float64           `json:"duration_seconds"`
	Model           Model             `json:"model"`
	Configurations  []Configuration   `json:"configurations"`
	Games           []GameRecord      `json:"games"`

	// Head-to-head games.
	Ratings []Rating `json:"ratings,omitempty"`
	// DrawParameter is the fitted Davidson nu.
	DrawParameter float64 `json:"draw_parameter,omitempty"`
	// HeadToHead[i][j] tallies configuration i against j, in
	// Configurations order.
	HeadToHead [][]Tally `json:"head_to_head,omitempty"`

	// Cooperative games.
	Cooperative []CoopStats `json:"cooperative,omitempty"`

	// MistakeConfig is the reference evaluator of the mistake analysis,
	// and Mistakes the distribution per configuration, in Configurations
	// order.
	MistakeConfig *MistakeConfig `json:"mistake_config,omitempty"`
	Mistakes      []MistakeStats `json:"mistakes,omitempty"`

	// Metrics are the game's behaviour metric definitions at the time of
	// the run, and Behaviour their values per configuration.
	Metrics   []Metric         `json:"metrics,omitempty"`
	Behaviour []BehaviourStats `json:"behaviour,omitempty"`
}

// Model records how ratings were computed.
type Model struct {
	Name       string  `json:"name"`
	Scale      string  `json:"scale"`
	Anchor     string  `json:"anchor"`
	PriorGames float64 `json:"prior_games"`
	Bootstrap  int     `json:"bootstrap"`
	CILevel    float64 `json:"ci_level"`
}

// Tally counts results from one side's point of view.
type Tally struct {
	Wins   int `json:"w"`
	Draws  int `json:"d"`
	Losses int `json:"l"`
}

// Games is the number of games tallied.
func (t Tally) Games() int { return t.Wins + t.Draws + t.Losses }

// Score is the points share, draws counting half; NaN with no games.
func (t Tally) Score() float64 {
	return (float64(t.Wins) + float64(t.Draws)/2) / float64(t.Games())
}

// Rating is one configuration's strength in a head-to-head run.
type Rating struct {
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
	Tally
	Stalls int `json:"stalls,omitempty"`
	// AvgThinkMS is the mean decision time.
	AvgThinkMS float64 `json:"avg_think_ms"`
}

// CoopStats is one configuration's record at cooperative tables.
type CoopStats struct {
	Name        string  `json:"name"`
	Games       int     `json:"games"`
	Successes   int     `json:"successes"`
	SuccessRate float64 `json:"success_rate"`
	SuccessLow  float64 `json:"success_low"`
	SuccessHigh float64 `json:"success_high"`
	MeanScore   float64 `json:"mean_score"`
	ScoreLow    float64 `json:"score_low"`
	ScoreHigh   float64 `json:"score_high"`
	MaxScore    int     `json:"max_score"`
	Stalls      int     `json:"stalls,omitempty"`
	AvgThinkMS  float64 `json:"avg_think_ms"`
}

// Analyze fills the statistics of res from its games. It is a pure
// function of the configurations, the games, the seed and the bootstrap
// size, so a committed result can always be recomputed.
func Analyze(res *Result, cooperative bool) error {
	if res.Model.Bootstrap <= 0 {
		res.Model.Bootstrap = 1000
	}
	index := make(map[string]int, len(res.Configurations))
	for i, c := range res.Configurations {
		index[c.Name] = i
	}
	think := make([]float64, len(res.Configurations))
	decisions := make([]int, len(res.Configurations))
	for _, g := range res.Games {
		for s, name := range g.Seats {
			i, ok := index[name]
			if !ok {
				return fmt.Errorf("bench: game seat %q is not a configuration", name)
			}
			if s < len(g.ThinkMS) {
				think[i] += g.ThinkMS[s]
			}
			if s < len(g.Decisions) {
				decisions[i] += g.Decisions[s]
			}
		}
	}
	avgThink := func(i int) float64 {
		if decisions[i] == 0 {
			return 0
		}
		return round3(think[i] / float64(decisions[i]))
	}
	analyzeMistakes(res, index)
	analyzeBehaviour(res, index)
	if cooperative {
		return analyzeCoop(res, index, avgThink)
	}
	return analyzeHeadToHead(res, index, avgThink)
}

func analyzeHeadToHead(res *Result, index map[string]int, avgThink func(int) float64) error {
	n := len(res.Configurations)
	anchor, ok := index[AnchorRandom]
	if !ok {
		return errors.New("bench: the random anchor is missing")
	}
	res.Model.Name, res.Model.Scale, res.Model.Anchor = "davidson", "elo", AnchorRandom
	res.Model.PriorGames, res.Model.CILevel = PriorGames, CILevel

	h2h := make([][]Tally, n)
	for i := range h2h {
		h2h[i] = make([]Tally, n)
	}
	stalls := make([]int, n)
	games := make([]stats.Game, 0, len(res.Games))
	for _, g := range res.Games {
		// Seat 0 holds configuration a and seat 1 the other one of the
		// pairing; a table of more than two seats alternates them (see
		// Schedule), and the game counts for the winner's configuration.
		if len(g.Seats) < 2 || g.Seats[0] == g.Seats[1] {
			return errors.New("bench: head-to-head game without two configurations")
		}
		a, b := index[g.Seats[0]], index[g.Seats[1]]
		for _, name := range g.Seats {
			if index[name] != a && index[name] != b {
				return errors.New("bench: head-to-head game with more than two configurations")
			}
		}
		winner := -1
		if g.Winner >= 0 && g.Winner < len(g.Seats) {
			winner = index[g.Seats[g.Winner]]
		}
		score := 0.5
		switch winner {
		case a:
			score = 1
			h2h[a][b].Wins++
			h2h[b][a].Losses++
		case b:
			score = 0
			h2h[a][b].Losses++
			h2h[b][a].Wins++
		default:
			h2h[a][b].Draws++
			h2h[b][a].Draws++
		}
		if g.Stalled {
			stalls[a]++
			stalls[b]++
		}
		games = append(games, stats.Game{A: a, B: b, Score: score})
	}
	r, err := stats.Rate(n, games, stats.RatingOptions{
		Fit:       stats.FitOptions{PriorGames: PriorGames},
		Anchor:    anchor,
		Resamples: res.Model.Bootstrap,
		Level:     CILevel,
		Seed:      DeriveSeed(res.Seed, "bootstrap", res.Game),
	})
	if err != nil {
		return err
	}
	res.HeadToHead = h2h
	res.DrawParameter = round3(r.Nu)
	res.Ratings = make([]Rating, n)
	for i, c := range res.Configurations {
		var t Tally
		for j := range h2h[i] {
			t.Wins += h2h[i][j].Wins
			t.Draws += h2h[i][j].Draws
			t.Losses += h2h[i][j].Losses
		}
		res.Ratings[i] = Rating{Name: c.Name, Rating: round1(r.Elo[i]), Low: round1(r.Low[i]), High: round1(r.High[i]),
			Tally: t, Stalls: stalls[i], AvgThinkMS: avgThink(i)}
	}
	return nil
}

func analyzeCoop(res *Result, index map[string]int, avgThink func(int) float64) error {
	res.Model.Name, res.Model.Scale, res.Model.Anchor = "cooperative", "success_rate", ""
	res.Model.PriorGames, res.Model.CILevel = 0, CILevel
	n := len(res.Configurations)
	scores := make([][]float64, n)
	out := make([]CoopStats, n)
	for i, c := range res.Configurations {
		out[i].Name = c.Name
	}
	for _, g := range res.Games {
		i := index[g.Seats[0]]
		for _, s := range g.Seats {
			if index[s] != i {
				return errors.New("bench: cooperative table with mixed configurations")
			}
		}
		out[i].Games++
		if g.Outcome == "victory" {
			out[i].Successes++
		}
		if g.Stalled {
			out[i].Stalls++
		}
		out[i].MaxScore = max(out[i].MaxScore, g.MaxScore)
		scores[i] = append(scores[i], float64(g.TeamScore))
	}
	for i := range out {
		if out[i].Games == 0 {
			continue
		}
		lo, hi := stats.Wilson(out[i].Successes, out[i].Games, CILevel)
		out[i].SuccessRate = round3(float64(out[i].Successes) / float64(out[i].Games))
		out[i].SuccessLow, out[i].SuccessHigh = round3(lo), round3(hi)
		m, mlo, mhi := stats.MeanInterval(scores[i], res.Model.Bootstrap, CILevel,
			DeriveSeed(res.Seed, "bootstrap", res.Game, out[i].Name))
		out[i].MeanScore, out[i].ScoreLow, out[i].ScoreHigh = round3(m), round3(mlo), round3(mhi)
		out[i].AvgThinkMS = avgThink(i)
	}
	res.Cooperative = out
	return nil
}

// Decode parses a results file, rejecting versions this code cannot read.
func Decode(raw []byte) (Result, error) {
	var res Result
	if err := json.Unmarshal(raw, &res); err != nil {
		return Result{}, err
	}
	if res.SchemaVersion < 1 || res.SchemaVersion > SchemaVersion {
		return Result{}, fmt.Errorf("bench: unsupported schema version %d", res.SchemaVersion)
	}
	return res, nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
