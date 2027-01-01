package bench_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	_ "github.com/recess/game-server/games/borderwatch"
	_ "github.com/recess/game-server/games/bureaucracy"
	_ "github.com/recess/game-server/games/centralyard"
	_ "github.com/recess/game-server/games/containmentprotocol"
	_ "github.com/recess/game-server/games/forgedprovenance"
	_ "github.com/recess/game-server/games/rootaccess"
	_ "github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot/bench"
)

func lookup(t *testing.T, id string) bench.Game {
	t.Helper()
	g, err := bench.Lookup(id)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestDeriveSeed(t *testing.T) {
	a := bench.DeriveSeed(1, "deal", "tictactoe", "0")
	if a != bench.DeriveSeed(1, "deal", "tictactoe", "0") {
		t.Fatal("DeriveSeed is not deterministic")
	}
	seen := map[int64]bool{a: true}
	for _, other := range []int64{
		bench.DeriveSeed(2, "deal", "tictactoe", "0"),
		bench.DeriveSeed(1, "deal", "tictactoe", "1"),
		bench.DeriveSeed(1, "deal", "tictactoe0"),
		bench.DeriveSeed(1, "dealtictactoe", "0"),
		bench.DeriveSeed(1, "bot", "tictactoe", "0"),
	} {
		if seen[other] {
			t.Errorf("seed collision: %d", other)
		}
		seen[other] = true
	}
	for i := int64(0); i < 1000; i++ {
		if bench.DeriveSeed(i, "x") < 0 {
			t.Fatal("negative seed")
		}
	}
}

func TestSchedule(t *testing.T) {
	jobs := bench.Schedule(3, 2, false, 2)
	if len(jobs) != 3*2*2 {
		t.Fatalf("%d jobs, want 12", len(jobs))
	}
	for k := 0; k < len(jobs); k += 2 {
		a, b := jobs[k], jobs[k+1]
		if a.Deal != b.Deal || a.Seats[0] != b.Seats[1] || a.Seats[1] != b.Seats[0] || a.Mirror != 0 || b.Mirror != 1 {
			t.Errorf("jobs %d and %d are not a mirrored pair: %+v %+v", k, k+1, a, b)
		}
	}
	// Three seats: the pair alternates from seat 0, swapped in the mirror.
	three := bench.Schedule(2, 1, false, 3)
	if len(three) != 2 || !slices.Equal(three[0].Seats, []int{0, 1, 0}) || !slices.Equal(three[1].Seats, []int{1, 0, 1}) {
		t.Errorf("three-seat schedule: %+v", three)
	}
	// With a panel, only pairs with a panel member meet: of 5
	// configurations with panel {0, 2}, the pairs 1-3, 1-4 and 3-4 do not.
	panel := bench.Schedule(5, 1, false, 2, 0, 2)
	if len(panel) != (10-3)*2 {
		t.Fatalf("%d panel jobs, want 14", len(panel))
	}
	for _, j := range panel {
		if j.Seats[0] != 0 && j.Seats[0] != 2 && j.Seats[1] != 0 && j.Seats[1] != 2 {
			t.Errorf("pair without a panel member: %+v", j)
		}
	}
	coop := bench.Schedule(2, 3, true, 4)
	if len(coop) != 6 || len(coop[0].Seats) != 4 || coop[5].Seats[3] != 1 {
		t.Errorf("cooperative schedule: %+v", coop)
	}
}

func TestResolve_ExpandsSweepsAndValidates(t *testing.T) {
	g := lookup(t, "centralyard")
	cfg, err := bench.ParseConfig([]byte(`{
		"deals": 1, "seed": 1,
		"configurations": [
			{"name": "easy", "profile": "easy"},
			{"name": "budget", "profile": "medium", "params": {"iterations": [100, 400], "exploration_c": {"from": 0.5, "to": 1.5, "step": 0.5}}},
			{"name": "geo", "profile": "medium", "params": {"iterations": {"from": 100, "to": 900, "factor": 3}}},
			{"name": "fixed", "profile": "hard", "params": {"aggressiveness": 0.2, "memory": 0.25}},
			{"name": "styled", "profile": "medium", "params": {"temperature": 0.1, "style_margin": 0.04, "tilt": 0.5}}
		]}`))
	if err != nil {
		t.Fatal(err)
	}
	cfgs, err := bench.Resolve(g, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range cfgs {
		names = append(names, c.Name)
	}
	want := []string{
		"random", "greedy", "easy",
		"budget@exploration_c=0.5,iterations=100", "budget@exploration_c=0.5,iterations=400",
		"budget@exploration_c=1,iterations=100", "budget@exploration_c=1,iterations=400",
		"budget@exploration_c=1.5,iterations=100", "budget@exploration_c=1.5,iterations=400",
		"geo@iterations=100", "geo@iterations=300", "geo@iterations=900",
		"fixed", "styled",
	}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("names:\n got %v\nwant %v", names, want)
	}
	if e := cfgs[len(cfgs)-1].Effective; e.Temperature != 0.1 || e.StyleMargin != 0.04 || e.TiltSensitivity != 0.5 || e.Iterations != 500 {
		t.Errorf("styled: %+v", e)
	}
	last := cfgs[len(cfgs)-2]
	if last.Effective.Aggressiveness != 0.2 || last.Effective.Forgetting != 0.75 || last.Effective.Iterations != 2000 || last.Group != "fixed" {
		t.Errorf("fixed: %+v", last.Effective)
	}
	if e := cfgs[4].Effective; e.Iterations != 400 || e.ExplorationC != 0.5 {
		t.Errorf("sweep values not applied: %+v", e)
	}

	for _, bad := range []struct{ game, config, want string }{
		{"tictactoe", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"aggressiveness":0.5}}]}`, "declares no parameter"},
		{"tictactoe", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"memory":0.5}}]}`, "declares no parameter"},
		{"rootaccess", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"memory":1.5}}]}`, "outside"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"iterations":1.5}}]}`, "integer"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"risk_aversion":2}}]}`, "outside"},
		{"tictactoe", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"temperature":1.5}}]}`, "outside"},
		{"tictactoe", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"tilt":-0.1}}]}`, "outside"},
		{"tictactoe", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"style_margin":0.05}}]}`, "declares no parameter"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"nope"}]}`, "unknown profile"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"random","profile":"easy"}]}`, "duplicate"},
		{"centralyard", `{"deals":0,"configurations":[{"name":"a","profile":"easy"}]}`, "deals"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"iterations":{"from":1,"to":5}}}]}`, "step"},
		{"containmentprotocol", `{"deals":1,"configurations":[{"name":"a","profile":"easy","params":{"iterations":10}}]}`, "declared: none"},
		{"borderwatch", `{"deals":1,"settings":{"gamemode":"orders"},"configurations":[{"name":"a","profile":"easy"}]}`, "reads no setting"},
		{"borderwatch", `{"deals":1,"table_size":3,"configurations":[{"name":"a","profile":"easy"}]}`, "cooperative"},
		{"borderwatch", `{"deals":1,"bootstrap":-1,"configurations":[{"name":"a","profile":"easy"}]}`, "bootstrap"},
		{"containmentprotocol", `{"deals":1,"configurations":[{"name":"a","profile":"easy"}],"mistakes":{"profile":"medium","iterations":10}}`, "cooperative"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy"}],"mistakes":{"profile":"medium"}}`, "iterations"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy"}],"mistakes":{"profile":"medium","iterations":10,"game_fraction":2}}`, "game_fraction"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy"}],"mistakes":{"profile":"nope","iterations":10}}`, "unknown profile"},
		{"centralyard", `{"deals":1,"configurations":[{"name":"a","profile":"easy"}],"mistakes":{"profile":"medium","iterations":10,"every":-1}}`, "negative"},
		{"centralyard", `{"deals":1,"panel":["nope"],"configurations":[{"name":"a","profile":"easy"}]}`, "not a configuration"},
		{"centralyard", `{"deals":1,"panel":["a","a"],"configurations":[{"name":"a","profile":"easy"}]}`, "twice"},
		{"containmentprotocol", `{"deals":1,"panel":["a"],"configurations":[{"name":"a","profile":"easy"}]}`, "head-to-head"},
	} {
		c, err := bench.ParseConfig([]byte(bad.config))
		if err == nil {
			_, err = bench.Resolve(lookup(t, bad.game), c)
		}
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s %s: got %v, want an error containing %q", bad.game, bad.config, err, bad.want)
		}
	}
	if _, err := bench.ParseConfig([]byte(`{"deals":1,"typo":2}`)); err == nil {
		t.Error("unknown config field accepted")
	}
}

// outcomes strips the machine-dependent timing from records.
func outcomes(recs []bench.GameRecord) []bench.GameRecord {
	out := make([]bench.GameRecord, len(recs))
	for i, r := range recs {
		r.ThinkMS, r.EvalMS = nil, 0
		out[i] = r
	}
	return out
}

// run plays config. Without greedy the greedy anchor sits out: its
// playouts make card games too slow for a test under -race.
func run(t *testing.T, game, config string, workers int, greedy bool) []bench.GameRecord {
	t.Helper()
	g := lookup(t, game)
	cfg, err := bench.ParseConfig([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	all, err := bench.Resolve(g, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var cfgs []bench.Configuration
	for _, c := range all {
		if greedy || c.Kind != bench.KindGreedy {
			cfgs = append(cfgs, c)
		}
	}
	recs, err := bench.Runner{Game: g, Config: cfg, Configurations: cfgs, Workers: workers}.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return outcomes(recs)
}

// A run's games, mistake samples and behaviour counters depend only on the
// seed, never on the worker count or the order games finish in.
func TestRun_IdenticalForAnyWorkerCount(t *testing.T) {
	cases := []struct{ game, config string }{
		{"tictactoe", `{"deals": 2, "seed": 11, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 30}},
			{"name": "b", "profile": "easy", "params": {"iterations": 60, "temperature": 0.3, "tilt": 1}}],
			"mistakes": {"profile": "medium", "iterations": 200}}`},
		{"borderwatch", `{"deals": 1, "seed": 5, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 20, "determinizations": 4, "memory": 0.5}}],
			"mistakes": {"profile": "medium", "iterations": 30, "determinizations": 4, "every": 3}}`},
		{"rootaccess", `{"deals": 1, "seed": 5, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 20, "determinizations": 4, "memory": 0.5}}],
			"mistakes": {"profile": "medium", "iterations": 30, "determinizations": 4, "every": 2}}`},
		{"centralyard", `{"deals": 1, "seed": 5, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 10, "determinizations": 2, "memory": 0.5,
				"temperature": 0.1, "style_margin": 0.05, "aggressiveness": 1, "risk_aversion": 0}}],
			"mistakes": {"profile": "medium", "iterations": 20, "determinizations": 2, "every": 3}}`},
		{"containmentprotocol", `{"deals": 2, "seed": 5, "table_size": 2, "configurations": [
			{"name": "policy", "profile": "medium"}]}`},
		{"bureaucracy", `{"deals": 2, "seed": 5, "configurations": [
			{"name": "policy", "profile": "medium", "params": {"aggressiveness": 0.8}}]}`},
		{"forgedprovenance", `{"deals": 2, "seed": 5, "configurations": [
			{"name": "policy", "profile": "medium", "params": {"risk_aversion": 0.2}}]}`},
	}
	for _, c := range cases {
		t.Run(c.game, func(t *testing.T) {
			greedy := c.game == "tictactoe"
			one := run(t, c.game, c.config, 1, greedy)
			four := run(t, c.game, c.config, 4, greedy)
			if !reflect.DeepEqual(one, four) {
				t.Fatalf("1 worker and 4 workers differ:\n%+v\n%+v", one, four)
			}
			samples, counted := 0, 0
			for _, g := range one {
				samples += len(g.Mistakes)
				if len(g.Counters) == len(g.Seats) {
					counted++
				}
			}
			if c.game != "containmentprotocol" && c.game != "bureaucracy" && c.game != "forgedprovenance" && samples == 0 {
				t.Error("no decision was evaluated")
			}
			if c.game != "tictactoe" && counted != len(one) {
				t.Errorf("%d of %d games have behaviour counters", counted, len(one))
			}
			if c.game == "tictactoe" {
				return // no deal: only the bots' seeds move
			}
			moved := strings.Replace(c.config, `"seed": `, `"seed": 1`, 1)
			if reflect.DeepEqual(one, run(t, c.game, moved, 2, greedy)) {
				t.Error("a different seed replayed the same games")
			}
		})
	}
}

func TestAnalyze_HeadToHead(t *testing.T) {
	res := bench.Result{
		Game: "x", Seed: 1,
		Configurations: []bench.Configuration{{Name: "random"}, {Name: "greedy"}, {Name: "bot"}},
		Model:          bench.Model{Bootstrap: 200},
	}
	add := func(a, b string, deal, winner int) {
		res.Games = append(res.Games, bench.GameRecord{Seats: []string{a, b}, Deal: deal, Winner: winner,
			ThinkMS: []float64{1, 3}, Decisions: []int{1, 1}})
	}
	for d := 0; d < 10; d++ {
		add("random", "greedy", d, 1)
		add("greedy", "random", d, d%3-1) // greedy wins, draws or loses
		add("random", "bot", d, 1)
		add("bot", "random", d, 0)
		add("greedy", "bot", d, 1)
		add("bot", "greedy", d, -1)
	}
	if err := bench.Analyze(&res, false); err != nil {
		t.Fatal(err)
	}
	r := res.Ratings
	if r[0].Rating != 0 || r[0].Low != 0 || r[0].High != 0 {
		t.Errorf("random anchor: %+v", r[0])
	}
	if !(r[2].Rating > r[1].Rating && r[1].Rating > 0) {
		t.Errorf("ordering: %+v", r)
	}
	if h := res.HeadToHead[1][0]; h.Wins+h.Draws+h.Losses != 20 {
		t.Errorf("greedy vs random tally %+v", h)
	}
	if res.HeadToHead[2][1] != (bench.Tally{Wins: 10, Draws: 10, Losses: 0}) {
		t.Errorf("bot vs greedy tally %+v", res.HeadToHead[2][1])
	}
	if r[2].Wins != 30 || r[2].Draws != 10 || r[2].Losses != 0 {
		t.Errorf("bot tally %+v", r[2].Tally)
	}
	if res.DrawParameter <= 0 {
		t.Errorf("draw parameter %v, want > 0", res.DrawParameter)
	}
	if r[0].AvgThinkMS != 2 {
		t.Errorf("avg think %v, want 2", r[0].AvgThinkMS)
	}
}

// TestAnalyze_ThreeSeatTables scores a game at a table of three for the
// configuration of the winning seat.
func TestAnalyze_ThreeSeatTables(t *testing.T) {
	res := bench.Result{
		Game: "x", Seed: 1,
		Configurations: []bench.Configuration{{Name: "random"}, {Name: "bot"}},
		Model:          bench.Model{Bootstrap: 100},
	}
	for d := 0; d < 4; d++ {
		// The bot wins from seat 2 when it holds seats 0 and 2, and from
		// seat 1 when it holds only seat 1.
		res.Games = append(res.Games,
			bench.GameRecord{Seats: []string{"bot", "random", "bot"}, Deal: d, Winner: 2,
				ThinkMS: []float64{1, 1, 1}, Decisions: []int{1, 1, 1}},
			bench.GameRecord{Seats: []string{"random", "bot", "random"}, Deal: d, Winner: 1, Mirror: 1,
				ThinkMS: []float64{1, 1, 1}, Decisions: []int{1, 1, 1}})
	}
	if err := bench.Analyze(&res, false); err != nil {
		t.Fatal(err)
	}
	if res.HeadToHead[1][0] != (bench.Tally{Wins: 8}) {
		t.Errorf("bot vs random tally %+v", res.HeadToHead[1][0])
	}
	res.Games = append(res.Games, bench.GameRecord{Seats: []string{"bot", "random", "greedy"}})
	if err := bench.Analyze(&res, false); err == nil {
		t.Error("a table of three configurations was rated")
	}
}

func TestAnalyze_Cooperative(t *testing.T) {
	res := bench.Result{Game: "x", Seed: 1, Configurations: []bench.Configuration{{Name: "random"}, {Name: "policy"}},
		Model: bench.Model{Bootstrap: 100}}
	for d := 0; d < 4; d++ {
		res.Games = append(res.Games,
			bench.GameRecord{Seats: []string{"random", "random"}, Outcome: "defeat", TeamScore: 0, MaxScore: 25},
			bench.GameRecord{Seats: []string{"policy", "policy"}, Outcome: map[bool]string{true: "victory", false: "completed"}[d < 3], TeamScore: 20 + d, MaxScore: 25})
	}
	if err := bench.Analyze(&res, true); err != nil {
		t.Fatal(err)
	}
	p := res.Cooperative[1]
	if p.Games != 4 || p.Successes != 3 || p.SuccessRate != 0.75 || p.MeanScore != 21.5 || p.MaxScore != 25 {
		t.Errorf("policy: %+v", p)
	}
	if !(p.SuccessLow < 0.75 && p.SuccessHigh > 0.75) {
		t.Errorf("success interval %+v", p)
	}
	if res.Cooperative[0].SuccessRate != 0 || res.Cooperative[0].SuccessHigh == 0 {
		t.Errorf("random: %+v", res.Cooperative[0])
	}
}

// Every metric a game declares gets a value from a short run: its counters
// are actually produced (a round counter that never fires would leave the
// per-round metrics empty).
func TestRun_EveryDeclaredMetricHasAValue(t *testing.T) {
	for _, c := range []struct{ game, config string }{
		{"borderwatch", `{"deals": 1, "seed": 3, "settings": {"game_mode": "orders"}, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 20, "determinizations": 4}}]}`},
		{"rootaccess", `{"deals": 1, "seed": 3, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 20, "determinizations": 4}}]}`},
		{"centralyard", `{"deals": 1, "seed": 3, "configurations": [
			{"name": "a", "profile": "easy", "params": {"iterations": 10, "determinizations": 2}}]}`},
		{"containmentprotocol", `{"deals": 1, "seed": 3, "configurations": [{"name": "a", "profile": "medium"}]}`},
	} {
		t.Run(c.game, func(t *testing.T) {
			g := lookup(t, c.game)
			cfg, err := bench.ParseConfig([]byte(c.config))
			if err != nil {
				t.Fatal(err)
			}
			cfgs, err := bench.Resolve(g, cfg)
			if err != nil {
				t.Fatal(err)
			}
			cfgs = append(cfgs[:1], cfgs[2:]...) // no greedy: too slow under -race
			runner := bench.Runner{Game: g, Config: cfg, Configurations: cfgs, Workers: 2}
			recs, err := runner.Run(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			res := bench.Result{Game: c.game, Seed: cfg.Seed, Model: bench.Model{Bootstrap: 20},
				Configurations: cfgs, Games: recs, Metrics: g.Metrics}
			if err := bench.Analyze(&res, g.Cooperative); err != nil {
				t.Fatal(err)
			}
			a := res.Behaviour[len(res.Behaviour)-1]
			for _, m := range g.Metrics {
				if _, ok := a.Values[m.Name]; !ok {
					t.Errorf("metric %s has no value: %+v", m.Name, a)
				}
			}
		})
	}
}

// Version 1 files (before the mistake analysis and behaviour metrics) stay
// readable, and reanalysing one leaves both analyses empty.
func TestDecode_ReadsEveryVersion(t *testing.T) {
	v1 := `{"schema_version": 1, "game": "tictactoe", "seed": 1, "deals": 1,
		"model": {"bootstrap": 50},
		"configurations": [{"name": "random", "kind": "random"}, {"name": "greedy", "kind": "greedy"}],
		"games": [{"seats": ["random", "greedy"], "deal": 0, "winner": 1, "moves": 7, "think_ms": [1, 2], "decisions": [4, 3]},
			{"seats": ["greedy", "random"], "deal": 0, "mirror": 1, "winner": 0, "moves": 7, "think_ms": [1, 2], "decisions": [4, 3]}]}`
	res, err := bench.Decode([]byte(v1))
	if err != nil {
		t.Fatal(err)
	}
	if err := bench.Analyze(&res, false); err != nil {
		t.Fatal(err)
	}
	if res.Mistakes != nil || res.Behaviour != nil || len(res.Ratings) != 2 {
		t.Errorf("version 1 reanalysed: mistakes %v, behaviour %v, ratings %v", res.Mistakes, res.Behaviour, res.Ratings)
	}

	v2 := strings.Replace(v1, `"schema_version": 1`, `"schema_version": 2,
		"mistake_config": {"profile": "medium", "iterations": 100, "every": 2},
		"metrics": [{"name": "m", "label": "M", "num": "x"}]`, 1)
	v2 = strings.Replace(v2, `"decisions": [4, 3]}`, `"decisions": [4, 3],
		"mistakes": [{"seat": 0, "ply": 2, "moves": 5, "best": 0.8, "chosen": 0.5}], "counters": [{"x": 2}, {}]}`, 1)
	res, err = bench.Decode([]byte(v2))
	if err != nil {
		t.Fatal(err)
	}
	if err := bench.Analyze(&res, false); err != nil {
		t.Fatal(err)
	}
	if len(res.Mistakes) != 2 || res.Mistakes[0].Samples != 1 || res.Mistakes[0].Mean != 0.3 {
		t.Errorf("version 2 mistakes: %+v", res.Mistakes)
	}
	if len(res.Behaviour) != 2 || res.Behaviour[0].Values["m"] != 2 {
		t.Errorf("version 2 behaviour: %+v", res.Behaviour)
	}

	if _, err := bench.Decode([]byte(`{"schema_version": 3}`)); err == nil {
		t.Error("a newer schema version was accepted")
	}
}

// A valid panel resolves, and the runner's schedule plays only the pairs
// with a panel member, found by name among the resolved configurations.
func TestRunnerJobs_PlaysOnlyThePanelPairs(t *testing.T) {
	g := lookup(t, "tictactoe")
	cfg, err := bench.ParseConfig([]byte(`{"deals": 1, "seed": 1, "panel": ["greedy", "b"],
		"configurations": [{"name": "a", "profile": "easy"}, {"name": "b", "profile": "easy"}, {"name": "c", "profile": "easy"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	cfgs, err := bench.Resolve(g, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// random, greedy, a, b, c: greedy is 1 and b is 3; an unknown name is skipped.
	if got := bench.PanelIndices(cfgs, []string{"greedy", "b", "nope"}); !slices.Equal(got, []int{1, 3}) {
		t.Errorf("PanelIndices = %v, want [1 3]", got)
	}
	r := bench.Runner{Game: g, Config: cfg, Configurations: cfgs}
	jobs := r.Jobs()
	// Of the 10 pairs of 5 configurations, random-a, random-c and a-c lack a panel member.
	if len(jobs) != (10-3)*2 {
		t.Fatalf("%d jobs, want 14", len(jobs))
	}
	for _, j := range jobs {
		if !slices.Contains(j.Seats, 1) && !slices.Contains(j.Seats, 3) {
			t.Errorf("pair without a panel member: %+v", j)
		}
	}
}
