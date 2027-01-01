// Command botbench measures bot strength: it plays bot configurations
// against each other and rates them, then writes a versioned results file
// and regenerates the charts and README under benchmarks/bots.
//
// # Usage
//
//	go run ./cmd/botbench run -game <game> -config <file> [-workers N] [-out DIR]
//	go run ./cmd/botbench report [-out DIR]
//	go run ./cmd/botbench analyze <results.json>...
//
// run plays the configurations in the config file plus the two anchors
// (random and greedy), writes <out>/<game>/<date>-<sha>.json and
// regenerates the report. report regenerates the charts and README from
// the committed results. Both also write the measured strength of each
// built-in profile (internal/bot/strength/measured.json, which the add-bot
// picker shows) when -out is the repository's benchmarks/bots. analyze recomputes the statistics of existing
// results files from their games, in place.
//
// From the repo root, `make bench-bots GAME=<game> [CONFIG=<file>]` runs
// it with the game's committed config. See docs/testing.md, section "Bot
// benchmark", for the config format and how to read the results.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/recess/game-server/cmd/botbench/internal/botbench"
	_ "github.com/recess/game-server/games/borderwatch"
	_ "github.com/recess/game-server/games/bureaucracy"
	_ "github.com/recess/game-server/games/centralyard"
	_ "github.com/recess/game-server/games/containmentprotocol"
	_ "github.com/recess/game-server/games/forgedprovenance"
	_ "github.com/recess/game-server/games/rootaccess"
	_ "github.com/recess/game-server/games/tictactoe"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := botbench.Main(ctx, os.Args[1:], botbench.DefaultEnv())
	stop()
	switch {
	case errors.Is(err, flag.ErrHelp):
		os.Exit(0)
	case errors.Is(err, botbench.ErrUsage):
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "botbench:", err)
		os.Exit(1)
	}
}
