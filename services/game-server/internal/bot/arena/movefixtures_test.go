package arena_test

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/arena"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/testutil/simgame"
)

// recorder collects the failures a check reports instead of failing the
// test, so the tests below can assert that a check fails. Fatalf stops the
// check like t.Fatalf does, through a panic that record recovers.
type recorder struct {
	testing.TB
	errs []string
}

type fatal struct{}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	panic(fatal{})
}

func (r *recorder) Fatal(args ...any) { r.Fatalf("%s", fmt.Sprint(args...)) }

func record(t *testing.T, check func(tb testing.TB)) []string {
	t.Helper()
	r := &recorder{TB: t}
	func() {
		defer func() {
			if v := recover(); v != nil {
				if _, ok := v.(fatal); !ok {
					panic(v)
				}
			}
		}()
		check(r)
	}()
	return r.errs
}

func ticTacToeSearch(game engine.Game) arena.MoveFixtureSearch {
	return arena.MoveFixtureSearch{
		Game: game,
		Deal: func(int64) (engine.GameState, error) {
			return (&tictactoe.TicTacToe{}).Init([]engine.Player{{ID: "x"}, {ID: "o"}})
		},
		Adapter: tictactoe.NewAdapter(),
		Games:   5,
	}
}

func TestCheckMoveFixtures_AppliesOfferedMoves(t *testing.T) {
	fixtures := []arena.MoveFixture{
		{Builder: "cellPayload", Args: []any{4.0}, Payload: map[string]any{"cell": 4.0}},
		{Builder: "cellPayload", Args: []any{8.0}, Payload: map[string]any{"cell": 8.0}},
	}
	if errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, ticTacToeSearch(&tictactoe.TicTacToe{}), fixtures)
	}); len(errs) > 0 {
		t.Fatal(errs)
	}
}

// Simultaneous phases: each phase player's legal moves are searched with
// that player on the move.
func TestCheckMoveFixtures_SearchesPhasePlayers(t *testing.T) {
	g := simgame.Game{Rounds: 2}
	search := arena.MoveFixtureSearch{
		Game: g,
		Deal: func(int64) (engine.GameState, error) {
			return g.Init([]engine.Player{{ID: "a"}, {ID: "b"}})
		},
		Adapter: simgame.Adapter{Pick: 2},
	}
	fixtures := []arena.MoveFixture{{Builder: "pick", Args: []any{2.0}, Payload: map[string]any{"pick": 2.0}}}
	if errs := record(t, func(tb testing.TB) { arena.CheckMoveFixtures(tb, search, fixtures) }); len(errs) > 0 {
		t.Fatal(errs)
	}
}

func TestCheckMoveFixtures_FailsOnAMoveNoStateOffers(t *testing.T) {
	fixtures := []arena.MoveFixture{{Builder: "cellPayload", Args: []any{4.0}, Payload: map[string]any{"square": 4.0}}}
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, ticTacToeSearch(&tictactoe.TicTacToe{}), fixtures)
	})
	if len(errs) != 1 || !strings.Contains(errs[0], `no state in 5 games offered {"square":4}`) {
		t.Fatalf("errors = %q", errs)
	}

	// A payload of the right shape with a value no state offers names one
	// the engine does offer.
	fixtures[0].Payload = map[string]any{"cell": 9.0}
	errs = record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, ticTacToeSearch(&tictactoe.TicTacToe{}), fixtures)
	})
	if len(errs) != 1 || !strings.Contains(errs[0], `same shape seen: "{\"cell\":`) {
		t.Fatalf("errors = %q", errs)
	}
}

// refusing is TicTacToe whose ValidateMove or ApplyMove refuses every move:
// an engine that offers a payload but no longer reads it.
type refusing struct {
	tictactoe.TicTacToe
	validate, apply bool
}

var errRefused = errors.New("refused")

func (r *refusing) ValidateMove(s engine.GameState, m engine.Move) error {
	if r.validate {
		return errRefused
	}
	return r.TicTacToe.ValidateMove(s, m)
}

func (r *refusing) ApplyMove(s engine.GameState, m engine.Move) (engine.GameState, error) {
	if r.apply {
		return s, errRefused
	}
	return r.TicTacToe.ApplyMove(s, m)
}

func TestCheckMoveFixtures_FailsWhenTheEngineCannotApply(t *testing.T) {
	fixtures := []arena.MoveFixture{{Builder: "cellPayload", Args: []any{4.0}, Payload: map[string]any{"cell": 4.0}}}
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, ticTacToeSearch(&refusing{apply: true}), fixtures)
	})
	// The fixture fails, and so does the random move that would continue
	// the game, which stops the search.
	if len(errs) != 2 || !strings.Contains(errs[0], "engine cannot apply") || !strings.Contains(errs[1], "apply") {
		t.Fatalf("errors = %q", errs)
	}
}

// listing is an adapter that lists fixed moves.
type listing struct {
	bot.BotAdapter
	moves []bot.BotMove
}

func (l listing) ValidMoves(bot.BotGameState) []bot.BotMove { return l.moves }

func TestCheckMoveFixtures_StopsAGameWithNoLegalMoves(t *testing.T) {
	search := ticTacToeSearch(&tictactoe.TicTacToe{})
	search.Adapter = listing{BotAdapter: tictactoe.NewAdapter()}
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, search, []arena.MoveFixture{{Payload: map[string]any{"cell": 4.0}}})
	})
	if len(errs) != 1 || !strings.Contains(errs[0], "no state in 5 games") {
		t.Fatalf("errors = %q", errs)
	}
}

func TestCheckMoveFixtures_FailsOnAnUndecodableLegalMove(t *testing.T) {
	search := ticTacToeSearch(&tictactoe.TicTacToe{})
	search.Adapter = listing{BotAdapter: tictactoe.NewAdapter(), moves: []bot.BotMove{"not json"}}
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, search, []arena.MoveFixture{{Payload: map[string]any{"cell": 4.0}}})
	})
	if len(errs) != 1 || !strings.Contains(errs[0], "legal move not json") {
		t.Fatalf("errors = %q", errs)
	}
}

func TestCheckMoveFixtures_FailsOnAPayloadThatIsNotJSON(t *testing.T) {
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, ticTacToeSearch(&tictactoe.TicTacToe{}),
			[]arena.MoveFixture{{Payload: map[string]any{"cell": math.NaN()}}})
	})
	if len(errs) != 1 {
		t.Fatalf("errors = %q", errs)
	}
}

func TestCheckMoveFixtures_FailsWhenTheEngineRefusesTheFixture(t *testing.T) {
	fixtures := []arena.MoveFixture{{Builder: "cellPayload", Args: []any{4.0}, Payload: map[string]any{"cell": 4.0}}}
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, ticTacToeSearch(&refusing{validate: true}), fixtures)
	})
	if len(errs) != 1 || !strings.Contains(errs[0], "engine refuses") {
		t.Fatalf("errors = %q", errs)
	}
}

func TestCheckMoveFixtures_StopsOnADealError(t *testing.T) {
	search := ticTacToeSearch(&tictactoe.TicTacToe{})
	search.Deal = func(int64) (engine.GameState, error) { return engine.GameState{}, errRefused }
	errs := record(t, func(tb testing.TB) {
		arena.CheckMoveFixtures(tb, search, []arena.MoveFixture{{Payload: map[string]any{"cell": 4.0}}})
	})
	if len(errs) != 1 || !strings.Contains(errs[0], "deal 0") {
		t.Fatalf("errors = %q", errs)
	}
}

func TestLoadMoveFixtures(t *testing.T) {
	write := func(t *testing.T, body string) {
		t.Helper()
		dir := t.TempDir()
		t.Chdir(dir)
		if err := os.MkdirAll(filepath.Dir(arena.MoveFixturesFile), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(arena.MoveFixturesFile, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("reads the fixtures", func(t *testing.T) {
		write(t, `[{"builder":"cellPayload","args":[4],"payload":{"cell":4}}]`)
		got := arena.LoadMoveFixtures(t)
		if len(got) != 1 || got[0].Builder != "cellPayload" || got[0].Payload["cell"] != 4.0 {
			t.Fatalf("fixtures = %+v", got)
		}
	})
	for name, body := range map[string]string{"empty": `[]`, "not JSON": `{`} {
		t.Run("fails on "+name, func(t *testing.T) {
			write(t, body)
			if errs := record(t, func(tb testing.TB) { arena.LoadMoveFixtures(tb) }); len(errs) != 1 {
				t.Fatalf("errors = %q", errs)
			}
		})
	}
	t.Run("fails without the file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if errs := record(t, func(tb testing.TB) { arena.LoadMoveFixtures(tb) }); len(errs) != 1 {
			t.Fatalf("errors = %q", errs)
		}
	})
}
