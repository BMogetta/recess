// Command simulate runs long-duration simulations to validate the rating and
// matchmaking systems before deploying changes to production.
//
// It creates a pool of simulated players with normally-distributed "true
// skill", repeatedly forms matches via the matchmaker, resolves outcomes
// probabilistically, feeds results into the Elo engine, and then measures
// how closely the computed MMRs converge to the ground-truth skill values.
//
// # Usage
//
//	go run ./cmd/simulate [flags]
//
// # Flags
//
//	-players    Number of simulated players (default 200)
//	-matches    Number of matches to simulate (default 10000)
//	-team-size  Players per team: 1..5 (default 1)
//	-teams      Teams per match: 2..8 (default 2)
//	-noise      Per-game performance noise σ (default 150)
//	-seed       RNG seed; 0 = random (default 0)
//	-verbose    Print convergence progress every 500 matches
//
// # Examples
//
//	# Standard 1v1, 10k matches
//	go run ./cmd/simulate -players 100 -matches 10000
//
//	# 5v5, 10k matches
//	go run ./cmd/simulate -players 200 -matches 10000 -team-size 5 -teams 2
//
//	# 2v2v2v2 free-for-all
//	go run ./cmd/simulate -players 100 -matches 5000 -team-size 2 -teams 4
//
//	# Solo FFA (8 players per match)
//	go run ./cmd/simulate -players 200 -matches 10000 -team-size 1 -teams 8
//
//	# Deterministic run for regression testing
//	go run ./cmd/simulate -seed 42 -verbose
//
// # Interpreting results
//
// | Metric            | Healthy range    | Meaning                          |
// |-------------------|------------------|----------------------------------|
// | Avg MMR Error     | <80 after 5k     | System finds true skill          |
// | Rating σ          | Close to skill σ | Distribution is not compressed   |
// | Match quality     | >0.7             | Matchmaker produces fair games   |
// | Q4 win-rate > Q1  | Always           | Better players win more          |
// | Convergence curve | Decreasing       | System improves over time        |
package main

import (
	"errors"
	"flag"
	"os"
	"time"

	"github.com/recess/game-server/cmd/simulate/internal/sim"
)

func main() {
	cfg, err := sim.ParseFlags(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		os.Exit(2)
	}
	sim.Main(cfg, os.Stdout, time.Now)
}
