// Command bot-runner plays ranked matches as an external API client, reusing
// the MCTS engine and adapters from game-server. It is intended for
// development, benchmarking, and — in later phases — production backfill when
// a human is waiting alone in queue.
//
// Usage (Phase 1, dev):
//
// The --bots flag accepts either username:profile or uuid:profile pairs.
// UUIDs skip the DB lookup, which is what you want when postgres is not
// reachable from the host (compose's data_network is internal by default).
// Grab the UUIDs with:
//
//	docker exec postgres psql -U game_server -d recess -tAc \
//	    "SELECT username||':'||id FROM players WHERE is_bot = TRUE ORDER BY username"
//
// Then:
//
//	go run ./cmd/bot-runner \
//	    --base-url http://localhost \
//	    --game-id rootaccess \
//	    --bots <easy-uuid>:easy,<hard-uuid>:hard \
//	    --games 10
//
// Username form (requires host-reachable postgres via DATABASE_URL):
//
//	export DATABASE_URL=postgres://game_server:recess@localhost:5432/recess
//	go run ./cmd/bot-runner ... --bots bot_easy_1:easy,bot_hard_1:hard ...
//
// Requirements for Phase 1:
//   - auth-service running with TEST_MODE=true (/auth/test-login enabled)
//   - seed-test executed — the bot accounts must exist with is_bot=TRUE
//   - match-service + game-server + ws-gateway reachable via baseURL
//
// Usage (Phase 3, backfill mode):
//
// In backfill mode the bots do NOT self-queue. They register in Redis
// (bot:known + bot:available), serve their own Asynq queue
// bot-activate:<bot-uuid>, and wait for match-service to pick them for a
// human who has waited past BACKFILL_THRESHOLD_SECS with no human opponent
// in reach. match-service
// must run with BACKFILL_ENABLED=true. Redis must be reachable from the host,
// and BOT_SERVICE_SECRET must match auth-service's for /auth/bot-login.
// /auth/bot-login is not routed through Traefik: the bots sign in on
// auth-service directly at AUTH_SERVICE_URL (default http://auth-service:8081,
// the internal network address), so bot-runner must reach it. From the host,
// the dev compose override publishes auth-service on loopback:
//
//	export AUTH_SERVICE_URL=http://localhost:58081
//
//	export REDIS_URL=redis://bot-runner:$REDIS_PASSWORD_BOT_RUNNER@localhost:56379
//	go run ./cmd/bot-runner \
//	    --mode backfill \
//	    --base-url http://localhost \
//	    --game-id rootaccess \
//	    --bots <easy-uuid>:easy,<medium-uuid>:medium,<hard-uuid>:hard
//
// --games is ignored in backfill mode — bots stay resident until SIGINT.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/cmd/bot-runner/internal/app"
	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/config"

	// Game plugins: engine + bot adapter register from each package's init().
	_ "github.com/recess/game-server/games/borderwatch"
	_ "github.com/recess/game-server/games/bureaucracy"
	_ "github.com/recess/game-server/games/centralyard"
	_ "github.com/recess/game-server/games/forgedprovenance"
	_ "github.com/recess/game-server/games/rootaccess"
	_ "github.com/recess/game-server/games/tictactoe"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := app.ParseFlags(os.Args[1:], os.Getenv, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		os.Exit(0)
	case errors.Is(err, app.ErrUsage):
		os.Exit(2)
	case err != nil:
		log.Error("invalid arguments", "error", err)
		os.Exit(2)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Backfill mode needs a shared Redis client (for bot:known / bot:available)
	// and an Asynq RedisClientOpt (for the bot-activate queue subscription).
	var backfill app.Backfill
	if cfg.Redis != nil {
		rdb := redis.NewClient(cfg.Redis)
		defer func() { _ = rdb.Close() }()
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Error("redis ping failed", "error", err)
			os.Exit(1)
		}
		backfill = app.Backfill{Redis: rdb, AsynqOpts: asynqx.RedisOpt(cfg.Redis)}
	}

	bots, err := app.ResolveBots(ctx, log, cfg.Bots, os.Getenv("DATABASE_URL"), app.LookupBotIDs)
	if err != nil {
		log.Error("resolve bots", "error", err)
		if errors.Is(err, app.ErrNoDatabase) {
			os.Exit(2)
		}
		os.Exit(1)
	}

	newBot := app.NewBotFactory(log, cfg.BaseURL, cfg.GameID, client.Options{
		BotSecret: os.Getenv("BOT_SERVICE_SECRET"),
		AuthURL:   config.Env("AUTH_SERVICE_URL", "http://auth-service:8081"),
	})
	app.RunBots(ctx, log, cfg, bots, newBot, backfill)
}
