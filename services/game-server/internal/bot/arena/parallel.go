package arena

import (
	"context"
	"encoding/json"
	"reflect"
	"sync"
	"testing"

	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/bot/mcts"
	"github.com/recess/game-server/internal/domain/engine"
)

// CheckParallelSearch runs n searches at once on the same root state with one
// shared adapter, the way concurrent games share an adapter factory's
// output, and fails if the root state changed or a returned move is not
// legal. Run it under -race: aliasing between Clone, Determinize and
// ApplyMove shows up as a data race.
func CheckParallelSearch(t *testing.T, adapter bot.BotAdapter, root engine.GameState, n int, cfg bot.BotConfig) {
	t.Helper()
	before, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	state := bot.NewBotState(root)
	legal := adapter.ValidMoves(state)
	player := root.CurrentPlayerID

	var wg sync.WaitGroup
	moves := make([]bot.BotMove, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			moves[i], errs[i] = mcts.Search(context.Background(), state, player, adapter, cfg)
		}(i)
	}
	wg.Wait()

	for i := range moves {
		if errs[i] != nil {
			t.Fatalf("search %d: %v", i, errs[i])
		}
		found := false
		for _, m := range legal {
			if m == moves[i] {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("search %d returned an illegal move %s", i, moves[i])
		}
	}
	after, _ := json.Marshal(root)
	var b, a any
	_ = json.Unmarshal(before, &b)
	_ = json.Unmarshal(after, &a)
	if !reflect.DeepEqual(a, b) {
		t.Error("parallel searches mutated the root state")
	}
}
