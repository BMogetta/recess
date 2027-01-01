package forgedprovenance

import (
	"bytes"
	"context"
	"log/slog"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
)

// decider picks a move for a player in a state, as the runtime asks a bot.
type decider func(st engine.GameState, p engine.PlayerID) map[string]any

func policyBots(t *testing.T, st engine.GameState, seed int64) decider {
	t.Helper()
	bots := map[engine.PlayerID]*Adapter{}
	for i, id := range wireOf(t, st).Players {
		p := bot.PersonalityProfile{Aggressiveness: float64(i%3) / 2, RiskAversion: float64((i+1)%3) / 2}
		bots[engine.PlayerID(id)] = newSeededAdapter(p, seed+int64(i))
	}
	return func(st engine.GameState, p engine.PlayerID) map[string]any {
		t.Helper()
		a := bots[p]
		m, err := a.Decide(bot.NewBotState(st), p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		view := st
		view.CurrentPlayerID = p
		if !slices.Contains(a.ValidMoves(bot.NewBotState(view)), m) {
			t.Fatalf("decided %s, which ValidMoves does not list", m)
		}
		payload, _ := m.Payload()
		return payload
	}
}

// randomBots picks uniform random legal moves.
func randomBots(seed int64) decider {
	rng := rand.New(rand.NewSource(seed))
	a := NewAdapter()
	return func(st engine.GameState, p engine.PlayerID) map[string]any {
		view := st
		view.CurrentPlayerID = p
		moves := a.ValidMoves(bot.NewBotState(view))
		payload, _ := moves[rng.Intn(len(moves))].Payload()
		return payload
	}
}

// playOut plays st to the end the way the runtime does: an opening is
// decided by every phase player against the phase state, then revealed in
// seat order. seats maps players to the decider playing them.
func playOut(t *testing.T, st engine.GameState, seats func(engine.PlayerID) decider) (engine.GameState, int) {
	t.Helper()
	moves := 0
	for moves < 3000 {
		if over, _ := game.IsOver(st); over {
			return st, moves
		}
		if order := game.SimultaneousPlayers(st); len(order) > 0 {
			payloads := make([]map[string]any, len(order))
			for i, p := range order {
				payloads[i] = seats(p)(st, p)
				if err := game.ValidateMove(st, move(p, payloads[i])); err != nil {
					t.Fatalf("opening %s %v: %v", p, payloads[i], err)
				}
			}
			for i, p := range order {
				next, err := game.ApplyMove(st, move(p, payloads[i]))
				if err != nil {
					t.Fatal(err)
				}
				st = next
				moves++
			}
			continue
		}
		p := st.CurrentPlayerID
		st = mustApply(t, st, p, seats(p)(st, p))
		moves++
	}
	t.Fatal("the game did not end in 3000 moves")
	return st, 0
}

func TestBots_PlayEveryTableSizeToTheEnd(t *testing.T) {
	games := arena.Sized(20, 4)
	for n := 3; n <= 6; n++ {
		reasons := map[string]int{}
		for s := 0; s < games; s++ {
			st, err := newSeededGame(players(n), int64(100*n+s))
			if err != nil {
				t.Fatal(err)
			}
			bots := policyBots(t, st, int64(s))
			end, _ := playOut(t, st, func(engine.PlayerID) decider { return bots })
			w := wireOf(t, end)
			over, res := game.IsOver(end)
			if !over || res.WinnerID == nil || string(*res.WinnerID) != w.WinnerID || w.eliminated(w.WinnerID) {
				t.Fatalf("%d players: bad end %+v %+v", n, res, w)
			}
			reasons[w.EndReason]++
		}
		t.Logf("%d players: end reasons %v", n, reasons)
	}
}

// TestBots_BeatRandomPlay seats one policy bot against two random movers
// and checks that it wins more than its third of the games (about 37 percent
// over large samples). The light run under -race plays a
// deterministic prefix of the full sample.
func TestBots_BeatRandomPlay(t *testing.T) {
	games := arena.Sized(300, 150)
	wins := 0
	for s := 0; s < games; s++ {
		st, err := newSeededGame(players(3), int64(s))
		if err != nil {
			t.Fatal(err)
		}
		hero := pid(s % 3)
		policy := policyBots(t, st, int64(s))
		random := randomBots(int64(s))
		end, _ := playOut(t, st, func(p engine.PlayerID) decider {
			if p == hero {
				return policy
			}
			return random
		})
		if wireOf(t, end).WinnerID == string(hero) {
			wins++
		}
	}
	t.Logf("the policy won %d of %d games against two random players", wins, games)
	if share := float64(wins) / float64(games); share < 0.35 {
		t.Fatalf("the policy won %d of %d games against two random players", wins, games)
	}
}

// TestDecide_UsesOnlyTheOwnView checks the bot decides the same move from
// the full state as from its filtered view.
func TestDecide_UsesOnlyTheOwnView(t *testing.T) {
	for s := int64(0); s < int64(arena.Sized(10, 3)); s++ {
		st, _ := newSeededGame(players(4), s)
		rng := rand.New(rand.NewSource(s))
		for step := 0; step < 80; step++ {
			if over, _ := game.IsOver(st); over {
				break
			}
			p := st.CurrentPlayerID
			if order := game.SimultaneousPlayers(st); len(order) > 0 {
				p = order[rng.Intn(len(order))]
			}
			full := newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.6}, s)
			view := newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.6}, s)
			a, errA := full.Decide(bot.NewBotState(st), p)
			b, errB := view.Decide(bot.NewBotState(game.FilterState(st, p)), p)
			if errA != nil || errB != nil || a != b {
				t.Fatalf("full state %s (%v), view %s (%v)", a, errA, b, errB)
			}
			payload, _ := a.Payload()
			next, err := game.ApplyMove(st, move(p, payload))
			if err != nil {
				t.Fatal(err)
			}
			st = next
		}
	}
}

func TestDecide_RefusesWhenNotOnTheMove(t *testing.T) {
	st := table(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0)
	if _, err := NewAdapter().Decide(bot.NewBotState(st), pid(1)); err == nil {
		t.Fatal("decided off turn")
	}
	if _, err := NewAdapter().Decide(bot.NewBotState(st), "stranger"); err == nil {
		t.Fatal("decided for a stranger")
	}
}

func TestPolicy_NeverBidsIntoItsOwnForgery(t *testing.T) {
	// Seat 0 holds no tile and its forgery tops its stack: the bid it must
	// make is the minimum, and in the bidding it passes.
	st := table(t, [][]string{{}, {R}, {R}}, [][]string{{R, F}, {R}, {R}}, 0)
	w := wireOf(t, st)
	if got := decide(&w, sid(0), styleFor(0, 1), rand.New(rand.NewSource(1))); got.kind != ActionBid || got.amount != 1 {
		t.Fatalf("forced bid %+v", got)
	}
	st = mustApply(t, table(t, [][]string{{R}, {R}, {R}}, [][]string{{F}, {R}, {R}}, 1), pid(1), bid(1))
	st = mustApply(t, st, pid(2), pass())
	w = wireOf(t, st)
	if got := decide(&w, sid(0), styleFor(0, 1), rand.New(rand.NewSource(1))); got.kind != ActionPass {
		t.Fatalf("raise over its own forgery: %+v", got)
	}
}

func TestPolicy_AppraisesTheSafestStack(t *testing.T) {
	// Seat 1 bid (its stack is likely clean); seat 2 owns all four tiles.
	st := table(t, [][]string{{R}, {R, R}, {R, R, F}}, [][]string{{R}, {R}, {R}}, 1)
	st = mustApply(t, st, pid(1), bid(1))
	st = mustApply(t, st, pid(2), pass())
	st = mustApply(t, st, pid(0), bid(3))
	w := wireOf(t, game.FilterState(st, pid(0)))
	if got := decide(&w, sid(0), styleFor(0.5, 0.5), rand.New(rand.NewSource(1))); got.player != sid(1) {
		t.Fatalf("revealed %s, want the bidder's stack", got.player)
	}
}

// TestDeterminize_LeavesOutOfRangeCountsAlone feeds views whose counts the
// game cannot produce: the bot must not size a sample from them, so the view
// comes back unchanged (no tiles dealt, no new seed). The small cases come
// first: without the bound they fail at once on the changed state, before
// the huge ones would try to allocate.
func TestDeterminize_LeavesOutOfRangeCountsAlone(t *testing.T) {
	a := newSeededAdapter(bot.PersonalityProfile{}, 1)
	cases := []struct{ hand, stack int }{
		{-1, 0}, {0, -1}, {-3, 4}, {3, 2}, {tilesPerPlayer + 1, 0}, {0, tilesPerPlayer + 1},
		{1 << 40, 0}, {0, 1 << 40},
	}
	for _, c := range cases {
		st := table(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0)
		st.Data["hand_counts"].(map[string]any)[sid(1)] = float64(c.hand)
		st.Data["stack_counts"].(map[string]any)[sid(1)] = float64(c.stack)
		want := bot.NewBotState(st).Clone().EngineState()
		got := a.Determinize(bot.NewBotState(st), pid(0)).EngineState()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("counts %+v: the view changed:\n got %v\nwant %v", c, got.Data, want.Data)
		}
	}
}

// TestDeterminize_SamplesWithinTheTilesAPlayerStartsWith is the in-range
// side of the bound: counts up to the tiles a player starts with are
// sampled, never to more tiles than that.
func TestDeterminize_SamplesWithinTheTilesAPlayerStartsWith(t *testing.T) {
	a := newSeededAdapter(bot.PersonalityProfile{}, 2)
	for hand := 0; hand <= tilesPerPlayer; hand++ {
		stack := tilesPerPlayer - hand
		st := table(t, [][]string{{R}, {R}, {R}}, [][]string{{R}, {R}, {R}}, 0)
		st.Data["hand_counts"].(map[string]any)[sid(1)] = float64(hand)
		st.Data["stack_counts"].(map[string]any)[sid(1)] = float64(stack)
		d := wireOf(t, a.Determinize(bot.NewBotState(st), pid(0)).EngineState())
		if len(d.Hands[sid(1)]) != hand || len(d.Stacks[sid(1)]) != stack {
			t.Fatalf("counts %d+%d: sampled %d in hand and %d in the stack", hand, stack, len(d.Hands[sid(1)]), len(d.Stacks[sid(1)]))
		}
	}
}

func TestDeterminize_KeepsPublicCountsAndOwnTiles(t *testing.T) {
	st := table(t, [][]string{{R, F}, {R, R}, {R}}, [][]string{{R}, {R, F}, {F, R}}, 0)
	a := newSeededAdapter(bot.PersonalityProfile{}, 3)
	for i := 0; i < 30; i++ {
		d := wireOf(t, a.Determinize(bot.NewBotState(st), pid(0)).EngineState())
		if !slices.Equal(d.Hands[sid(0)], []string{R, F}) || !slices.Equal(d.Stacks[sid(0)], []string{R}) {
			t.Fatal("the observer's own tiles changed")
		}
		for q := 1; q < 3; q++ {
			id := sid(q)
			if len(d.Hands[id]) != d.HandCounts[id] || len(d.Stacks[id]) != d.StackCounts[id] {
				t.Fatalf("seat %d: %v / %v", q, d.Hands[id], d.Stacks[id])
			}
			if count(d.Hands[id], F)+count(d.Stacks[id], F) > 1 {
				t.Fatalf("seat %d owns two forgeries", q)
			}
		}
	}
}

// TestLogs_NeverShowHiddenTiles plays whole games with the default logger
// captured: the game and its bot write nothing, so no hidden tile can reach
// a log.
func TestLogs_NeverShowHiddenTiles(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	for s := int64(0); s < 3; s++ {
		st, _ := newSeededGame(players(4), s)
		bots := policyBots(t, st, s)
		playOut(t, st, func(engine.PlayerID) decider { return bots })
	}
	if strings.Contains(buf.String(), tileForgery) || strings.Contains(buf.String(), tileRelic) || buf.Len() > 0 {
		t.Fatalf("the game logged: %s", buf.String())
	}
}

// TestArena_PlaysThroughTheOpening runs bots through arena.Play, as the
// benchmark does, with filtered views.
func TestArena_PlaysThroughTheOpening(t *testing.T) {
	var ps []engine.Player
	bots := map[engine.PlayerID]*bot.BotPlayer{}
	for i := 0; i < 3; i++ {
		bp := bot.NewBotPlayer(gameID, newSeededAdapter(bot.PersonalityProfile{Aggressiveness: 0.5}, int64(i)), bot.BotConfig{}, nil)
		id := engine.PlayerID(bp.ID.String())
		ps = append(ps, engine.Player{ID: id})
		bots[id] = bp
	}
	st, err := newSeededGame(ps, 5)
	if err != nil {
		t.Fatal(err)
	}
	out, err := arena.Play(context.Background(), game, st, bots, arena.Options{Filtered: true})
	if err != nil {
		t.Fatal(err)
	}
	if over, res := game.IsOver(out.State); !over || res.WinnerID == nil {
		t.Fatalf("no winner: %+v", res)
	}
}
