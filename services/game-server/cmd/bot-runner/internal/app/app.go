// Package app holds the configuration and startup of cmd/bot-runner: flag
// parsing, resolving bot usernames to player IDs, and starting one runner
// per bot.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	"github.com/recess/game-server/cmd/bot-runner/internal/runner"
)

// Modes of the command.
const (
	// ModeAutonomous: each bot queues itself for ranked games.
	ModeAutonomous = "autonomous"
	// ModeBackfill: each bot waits for match-service activations on its
	// Asynq queue.
	ModeBackfill = "backfill"
)

// ErrUsage wraps a flag that did not parse; the flag package has printed
// the error and the usage already.
var ErrUsage = errors.New("usage")

// ErrNoDatabase is returned by ResolveBots when a bot is given by username
// and there is no database to look it up in.
var ErrNoDatabase = errors.New("DATABASE_URL required to resolve usernames; pass UUIDs in --bots to skip the lookup")

// BotSpec is one entry of --bots. Exactly one of Username and ID is set at
// parse time: an identifier that parses as a UUID fills ID and skips the
// database lookup, anything else fills Username, and ResolveBots fills ID.
type BotSpec struct {
	Username string
	ID       uuid.UUID
	Profile  string
}

// Label names the bot in logs: its username, or the start of its ID.
func (s BotSpec) Label() string {
	if s.Username != "" {
		return s.Username
	}
	return s.ID.String()[:8]
}

// Config is the parsed command line.
type Config struct {
	BaseURL string
	GameID  string
	Bots    []BotSpec
	// Games is the number of games per bot (0 = until SIGINT); ignored in
	// backfill mode.
	Games int
	Mode  string
	// Redis is set in backfill mode only, from --redis-url or $REDIS_URL.
	Redis *redis.Options
}

// ParseFlags parses and validates the command line arguments (without the
// program name). getenv reads the environment. Flag errors and the -h
// usage go to output; -h returns flag.ErrHelp, a flag that does not parse
// ErrUsage.
func ParseFlags(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	fs := flag.NewFlagSet("bot-runner", flag.ContinueOnError)
	fs.SetOutput(output)
	var cfg Config
	var botsFlag, redisURL string
	fs.StringVar(&cfg.BaseURL, "base-url", "http://localhost", "HTTP origin for API + WS (through Traefik)")
	fs.StringVar(&cfg.GameID, "game-id", "rootaccess", "game to queue for (rootaccess | tictactoe | centralyard | borderwatch | bureaucracy | forgedprovenance)")
	fs.StringVar(&botsFlag, "bots", "", "comma-separated username:profile pairs, e.g. bot_easy_1:easy,bot_hard_1:hard")
	fs.IntVar(&cfg.Games, "games", 1, "games per bot (0 = unbounded until SIGINT); ignored in backfill mode")
	fs.StringVar(&cfg.Mode, "mode", ModeAutonomous, "autonomous = self-queue Phase 1 behavior; backfill = wait for match-service activations on the bot's Asynq queue")
	fs.StringVar(&redisURL, "redis-url", "", "Redis URL (backfill mode only); falls back to $REDIS_URL")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Config{}, err
		}
		return Config{}, fmt.Errorf("%w: %w", ErrUsage, err)
	}

	bots, err := ParseBots(botsFlag)
	if err != nil {
		return Config{}, fmt.Errorf("parse --bots: %w", err)
	}
	if len(bots) == 0 {
		return Config{}, errors.New("at least one bot required, see --bots")
	}
	cfg.Bots = bots

	switch cfg.Mode {
	case ModeAutonomous:
	case ModeBackfill:
		if redisURL == "" {
			redisURL = getenv("REDIS_URL")
		}
		if redisURL == "" {
			return Config{}, errors.New("backfill mode requires --redis-url or $REDIS_URL")
		}
		opt, err := redis.ParseURL(redisURL)
		if err != nil {
			return Config{}, fmt.Errorf("parse redis url: %w", err)
		}
		cfg.Redis = opt
	default:
		return Config{}, fmt.Errorf("--mode must be 'autonomous' or 'backfill', got %q", cfg.Mode)
	}
	return cfg, nil
}

// ParseBots parses a comma-separated list of <id>:<profile> pairs where <id>
// is either a UUID (direct) or a bot username (to be resolved via DB).
func ParseBots(s string) ([]BotSpec, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	specs := make([]BotSpec, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, ":", 2)
		if len(kv) != 2 || kv[0] == "" || kv[1] == "" {
			return nil, fmt.Errorf("invalid bot spec %q, expected id:profile", p)
		}
		ident := strings.TrimSpace(kv[0])
		profile := strings.TrimSpace(kv[1])
		if id, err := uuid.Parse(ident); err == nil {
			specs = append(specs, BotSpec{ID: id, Profile: profile})
		} else {
			specs = append(specs, BotSpec{Username: ident, Profile: profile})
		}
	}
	return specs, nil
}

// Lookup returns the player IDs of the bot accounts among usernames, from
// the database at dbURL.
type Lookup func(ctx context.Context, dbURL string, usernames []string) (map[string]uuid.UUID, error)

// ResolveBots fills the ID of every spec given by username through lookup,
// and returns the specs that have one. A username with no bot account is
// logged and left out. The database is only needed (and dbURL only
// required) when some spec carries a username.
func ResolveBots(ctx context.Context, log *slog.Logger, specs []BotSpec, dbURL string, lookup Lookup) ([]BotSpec, error) {
	var usernames []string
	for _, s := range specs {
		if s.ID == uuid.Nil {
			usernames = append(usernames, s.Username)
		}
	}
	if len(usernames) == 0 {
		return specs, nil
	}
	if dbURL == "" {
		return nil, ErrNoDatabase
	}
	resolved, err := lookup(ctx, dbURL, usernames)
	if err != nil {
		return nil, fmt.Errorf("resolve bot IDs: %w", err)
	}
	out := make([]BotSpec, 0, len(specs))
	for _, s := range specs {
		if s.ID == uuid.Nil {
			id, ok := resolved[s.Username]
			if !ok {
				log.ErrorContext(ctx, "bot not found in DB (is_bot=TRUE filter)", "username", s.Username)
				continue
			}
			s.ID = id
		}
		out = append(out, s)
	}
	return out, nil
}

// LookupBotIDs is the Lookup on the players table. It skips rows that are
// not flagged is_bot=TRUE, so a human account whose username collides with
// a bot slot is never impersonated.
func LookupBotIDs(ctx context.Context, dbURL string, usernames []string) (map[string]uuid.UUID, error) {
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return nil, fmt.Errorf("pg connect: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	rows, err := conn.Query(ctx,
		`SELECT username, id FROM players WHERE username = ANY($1) AND is_bot = TRUE`,
		usernames,
	)
	if err != nil {
		return nil, fmt.Errorf("query players: %w", err)
	}
	defer rows.Close()

	out := make(map[string]uuid.UUID, len(usernames))
	for rows.Next() {
		var username string
		var id uuid.UUID
		if err := rows.Scan(&username, &id); err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		out[username] = id
	}
	return out, rows.Err()
}

// Bot is one running bot: *runner.Runner.
type Bot interface {
	Run(ctx context.Context, numGames int) error
	RunBackfill(ctx context.Context, rdb *redis.Client, asynqOpts asynq.RedisClientOpt) error
}

// BotFactory builds the Bot for spec.
type BotFactory func(spec BotSpec) (Bot, error)

// NewBotFactory builds runners that play gameID through the API at baseURL.
func NewBotFactory(log *slog.Logger, baseURL, gameID string, opts client.Options) BotFactory {
	return func(spec BotSpec) (Bot, error) {
		c, err := client.New(baseURL, spec.ID, opts)
		if err != nil {
			return nil, fmt.Errorf("client init: %w", err)
		}
		r, err := runner.New(log, spec.Label(), spec.ID, gameID, spec.Profile, c)
		if err != nil {
			return nil, fmt.Errorf("runner init: %w", err)
		}
		return r, nil
	}
}

// Backfill is what backfill mode needs: the Redis client for bot:known and
// bot:available, and the Asynq connection for the bot-activate queue.
type Backfill struct {
	Redis     *redis.Client
	AsynqOpts asynq.RedisClientOpt
}

// RunBots starts one bot per spec and waits until all of them return: in
// backfill mode they serve activations until ctx ends, otherwise each
// plays cfg.Games games. A bot that fails to build or exits with an error
// is logged; the others keep running.
func RunBots(ctx context.Context, log *slog.Logger, cfg Config, specs []BotSpec, newBot BotFactory, backfill Backfill) {
	var wg sync.WaitGroup
	for _, spec := range specs {
		label := spec.Label()
		b, err := newBot(spec)
		if err != nil {
			log.ErrorContext(ctx, "bot init", "bot", label, "error", err)
			continue
		}
		wg.Go(func() {
			var err error
			if cfg.Mode == ModeBackfill {
				err = b.RunBackfill(ctx, backfill.Redis, backfill.AsynqOpts)
			} else {
				err = b.Run(ctx, cfg.Games)
			}
			if err != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "runner exited with error", "bot", label, "error", err)
			}
		})
	}
	wg.Wait()
}
