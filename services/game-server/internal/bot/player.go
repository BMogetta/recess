package bot

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
)

// ErrNoMoves is returned when a search is requested on a state with no legal
// moves. Defined here (not in mcts) so callers can use errors.Is without
// importing mcts, and so mcts can return it without creating an import cycle.
var ErrNoMoves = errors.New("mcts: no legal moves available")

// SearchFunc is the signature of the MCTS search function.
// Inject mcts.Search at construction time to avoid an import cycle between
// the bot package (interfaces) and the mcts package (implementation).
type SearchFunc func(
	ctx context.Context,
	root BotGameState,
	playerID engine.PlayerID,
	adapter BotAdapter,
	cfg BotConfig,
) (BotMove, error)

// BotPlayer represents a single bot instance attached to a game session.
// It holds the adapter and config needed to run MCTS and produce a move payload.
//
// BotPlayer does not store game state between calls: all state is passed in
// via DecideMove. The only state it keeps is its tilt (see Tilt), tied to a
// session with BindSession. A BotPlayer must not be copied.
type BotPlayer struct {
	// ID is the store.Player UUID for this bot.
	// Bots are registered as real player rows so AddPlayerToRoom works unchanged.
	ID uuid.UUID

	// GameID identifies which game this bot plays (e.g. "tictactoe").
	GameID string

	// Adapter is the game-specific MCTS bridge.
	Adapter BotAdapter

	// Config controls MCTS search parameters and personality.
	Config BotConfig

	// Search is the MCTS search function. Inject mcts.Search at construction.
	// Exposed as a field so tests can substitute a fast fake without running
	// full MCTS.
	Search SearchFunc

	// tilt is this bot's tilt, handed to the search through BotConfig.Tilt.
	tilt Tilt
}

// BindSession ties the bot's tilt to a session: a different session than the
// last one starts calm. Callers that reuse a BotPlayer across sessions (a
// room bot through rematches, a bot-runner bot across matches) call it
// before DecideMove; a BotPlayer used for one game needs no call.
func (bp *BotPlayer) BindSession(sessionID string) {
	bp.tilt.Bind(sessionID)
}

// TiltLevel returns the bot's current tilt level in [0, 1].
func (bp *BotPlayer) TiltLevel() float64 {
	return bp.tilt.Level()
}

// NewBotPlayer constructs a BotPlayer with a freshly generated UUID.
// search must be mcts.Search (or a test double).
// Username convention for the store.Player row: "bot:<profile>:<8-char uuid prefix>"
// guarantees uniqueness across concurrent bot registrations.
func NewBotPlayer(gameID string, adapter BotAdapter, cfg BotConfig, search SearchFunc) *BotPlayer {
	return &BotPlayer{
		ID:      uuid.New(),
		GameID:  gameID,
		Adapter: adapter,
		Config:  cfg,
		Search:  search,
	}
}

// DecideMove runs MCTS on the given state and returns the move payload to apply.
// The payload is ready to pass directly to runtime.Service.ApplyMove.
//
// Config.MaxThinkTime is applied as a deadline on top of the caller's ctx.
// Callers may pass a tighter deadline; a looser one does not extend the
// think time.
//
// Returns ErrNoMoves if the state is terminal or has no legal moves.
// Returns context.Canceled or context.DeadlineExceeded if ctx is done before
// a move is found.
func (bp *BotPlayer) DecideMove(ctx context.Context, state engine.GameState) (map[string]any, error) {
	botState := NewBotState(state)

	// WithTimeout keeps the earlier of the caller's deadline and this one.
	if bp.Config.MaxThinkTime > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, bp.Config.MaxThinkTime)
		defer cancel()
	}

	var move BotMove
	var err error
	if d, ok := bp.Adapter.(Decider); ok {
		move, err = d.Decide(botState, engine.PlayerID(bp.ID.String()))
	} else {
		cfg := bp.Config
		cfg.Tilt = &bp.tilt
		move, err = bp.Search(ctx, botState, engine.PlayerID(bp.ID.String()), bp.Adapter, cfg)
	}
	if err != nil {
		if errors.Is(err, ErrNoMoves) {
			return nil, ErrNoMoves
		}
		return nil, fmt.Errorf("bot: DecideMove: %w", err)
	}

	payload, err := move.Payload()
	if err != nil {
		return nil, fmt.Errorf("bot: DecideMove: deserialize move: %w", err)
	}

	return payload, nil
}
