package runtime_test

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/games/tictactoe"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/testutil"
	"github.com/recess/game-server/internal/testutil/simgame"
)

// instantSearch plays the first legal move at once, so only pacing takes
// time.
func instantSearch(_ context.Context, root bot.BotGameState, _ engine.PlayerID, a bot.BotAdapter, _ bot.BotConfig) (bot.BotMove, error) {
	moves := a.ValidMoves(root)
	if len(moves) == 0 {
		return "", bot.ErrNoMoves
	}
	return moves[0], nil
}

// pacedTable seats a registered bot, on the move, and one other player at a
// tictactoe session with a turn timer of timeoutSecs (none when zero). The
// other player is a human when human is true, a bot otherwise. After the bot
// moves the turn goes to a player nobody plays, so the bot moves once.
func pacedTable(t *testing.T, human bool, timeoutSecs int, pacing bot.Pacing) (*runtime.Service, *testutil.FakeStore, store.GameSession, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	fs := testutil.NewFakeStore()
	var other store.Player
	if human {
		other, _ = fs.CreatePlayer(ctx, "alice")
	} else {
		other, _ = fs.CreateBotPlayer(ctx, "bot:easy:other", "easy")
	}
	me, _ := fs.CreateBotPlayer(ctx, "bot:easy:me", "easy")
	room, _ := fs.CreateRoom(ctx, store.CreateRoomParams{Code: "PACE0001", GameID: "tictactoe", OwnerID: other.ID, MaxPlayers: 2})
	_ = fs.AddPlayerToRoom(ctx, room.ID, other.ID, 0)
	_ = fs.AddPlayerToRoom(ctx, room.ID, me.ID, 1)

	state, err := (&tictactoe.TicTacToe{}).Init([]engine.Player{{ID: engine.PlayerID(other.ID.String())}, {ID: engine.PlayerID(me.ID.String())}})
	if err != nil {
		t.Fatal(err)
	}
	state.CurrentPlayerID = engine.PlayerID(me.ID.String())
	raw, _ := json.Marshal(state)
	var timeout *int
	if timeoutSecs > 0 {
		timeout = &timeoutSecs
	}
	session, _ := fs.CreateGameSession(ctx, room.ID, "tictactoe", raw, timeout, store.SessionModeCasual)

	svc := runtime.New(fs, &fakeRegistry{game: &handsOffGame{humanID: engine.PlayerID(uuid.NewString())}}, nil, nil, nil)
	svc.SetBotPacing(pacing)
	bp := makeBotPlayer(t, me.ID)
	bp.Search = instantSearch
	svc.RegisterBot(bp)
	return svc, fs, session, me.ID
}

// landing fires the bot and returns how long after the fire its move
// landed. It runs in a synctest bubble, so the wait costs no real time.
func landing(t *testing.T, svc *runtime.Service, fs *testutil.FakeStore, session store.GameSession, botID uuid.UUID) time.Duration {
	t.Helper()
	ctx := context.Background()
	start := time.Now()
	svc.MaybeFireBot(ctx, nil, session.ID, botID)
	for time.Since(start) < time.Minute {
		synctest.Wait()
		if s, _ := fs.GetGameSession(ctx, session.ID); s.MoveCount > 0 {
			return time.Since(start)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the bot never moved")
	return 0
}

// With a human at the table the bot's move lands 5 to 10 s after its turn
// starts.
func TestBotPacing_HumanSeatedLandsWithinRange(t *testing.T) {
	for range 10 {
		synctest.Test(t, func(t *testing.T) {
			svc, fs, session, botID := pacedTable(t, true, 120, bot.DefaultPacing)
			if got := landing(t, svc, fs, session, botID); got < 5*time.Second || got > 10*time.Second+10*time.Millisecond {
				t.Fatalf("move landed %v after the turn started, want [5s, 10s]", got)
			}
		})
	}
}

// Bots playing each other are not paced.
func TestBotPacing_BotsOnlyNoDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, fs, session, botID := pacedTable(t, false, 120, bot.DefaultPacing)
		if got := landing(t, svc, fs, session, botID); got != 0 {
			t.Fatalf("move landed %v after the turn started, want at once", got)
		}
	})
}

// The wait never runs into the bot's own turn timer: with a 10 s turn (the
// shortest a game allows) the move lands bot.PacingDeadlineMargin before it.
func TestBotPacing_CappedBeforeTheTurnDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, fs, session, botID := pacedTable(t, true, 10, bot.Pacing{Min: 10 * time.Second, Max: 10 * time.Second})
		want := 10*time.Second - bot.PacingDeadlineMargin
		if got := landing(t, svc, fs, session, botID); got != want {
			t.Fatalf("move landed %v after the turn started, want %v", got, want)
		}
	})
}

// A turn that ends while the bot waits (its timer fired, the game ended)
// drops the move instead of playing it into the next turn.
func TestBotPacing_TurnEndedDuringTheWaitDropsTheMove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		svc, fs, session, botID := pacedTable(t, true, 120, bot.Pacing{Min: 6 * time.Second, Max: 6 * time.Second})
		svc.MaybeFireBot(ctx, nil, session.ID, botID)
		time.Sleep(3 * time.Second)
		// The turn timer applied its penalty: the session moved on.
		if err := fs.UpdateSessionState(ctx, session.ID, session.State, session.MoveCount); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if moves, _ := fs.ListSessionMoves(ctx, session.ID, 10, 0); len(moves) != 0 {
			t.Fatalf("the bot played %d moves into a turn that had ended", len(moves))
		}
		if runtime.BotTurnInFlight(svc, session.ID) {
			t.Fatal("the bot turn is still in flight")
		}
	})
}

// The bots of a simultaneous phase share its start: each commit lands 5 to
// 10 s after the phase opened, not after the previous bot's commit.
func TestBotPacing_PhaseBotsShareTheTurnStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		e := newSimEnv(t, simgame.Game{Rounds: 2}, 1, 2)
		e.svc.SetBotPacing(bot.Pacing{Min: 6 * time.Second, Max: 6 * time.Second})
		start := time.Now()
		e.svc.WakeBot(ctx, nil, e.session.ID)
		var landed []time.Duration
		for len(landed) < 2 && time.Since(start) < time.Minute {
			synctest.Wait()
			commits, _ := e.fs.ListSimultaneousCommits(ctx, e.session.ID, e.session.MoveCount)
			for len(landed) < len(commits) {
				landed = append(landed, time.Since(start))
			}
			time.Sleep(10 * time.Millisecond)
		}
		if len(landed) != 2 {
			t.Fatalf("%d bots committed, want 2", len(landed))
		}
		for i, got := range landed {
			if got != 6*time.Second {
				t.Errorf("bot %d committed %v after the phase opened, want 6s", i, got)
			}
		}
	})
}
