package app

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/game-server/cmd/bot-runner/internal/client"
	"github.com/recess/game-server/cmd/bot-runner/internal/runner"
	_ "github.com/recess/game-server/games/tictactoe"
)

func noEnv(string) string { return "" }

func quietLog() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func TestParseFlagsDefaults(t *testing.T) {
	cfg, err := ParseFlags([]string{"--bots", "bot_easy_1:easy"}, noEnv, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		BaseURL: "http://localhost",
		GameID:  "rootaccess",
		Bots:    []BotSpec{{Username: "bot_easy_1", Profile: "easy"}},
		Games:   1,
		Mode:    ModeAutonomous,
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("defaults %+v, want %+v", cfg, want)
	}
}

func TestParseFlagsUsage(t *testing.T) {
	var out bytes.Buffer
	if _, err := ParseFlags([]string{"-h"}, noEnv, &out); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: %v", err)
	}
	for _, name := range []string{"-base-url", "-game-id", "-bots", "-games", "-mode", "-redis-url"} {
		if !strings.Contains(out.String(), name) {
			t.Errorf("usage lacks %s", name)
		}
	}
	if _, err := ParseFlags([]string{"--games", "x"}, noEnv, io.Discard); !errors.Is(err, ErrUsage) {
		t.Errorf("bad value: %v, want ErrUsage", err)
	}
}

func TestParseFlagsBackfill(t *testing.T) {
	id := uuid.New()
	args := []string{
		"--mode", "backfill", "--base-url", "http://x", "--game-id", "tictactoe", "--games", "0",
		"--bots", id.String() + ":hard",
	}
	env := func(k string) string {
		if k == "REDIS_URL" {
			return "redis://bot-runner:pw@env:6379"
		}
		return ""
	}
	cfg, err := ParseFlags(args, env, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != ModeBackfill || cfg.BaseURL != "http://x" || cfg.GameID != "tictactoe" || cfg.Games != 0 ||
		!reflect.DeepEqual(cfg.Bots, []BotSpec{{ID: id, Profile: "hard"}}) {
		t.Errorf("config %+v", cfg)
	}
	if cfg.Redis == nil || cfg.Redis.Addr != "env:6379" || cfg.Redis.Username != "bot-runner" {
		t.Errorf("redis from $REDIS_URL: %+v", cfg.Redis)
	}

	// --redis-url wins over the environment.
	cfg, err = ParseFlags(append(args, "--redis-url", "redis://flag:6379"), env, io.Discard)
	if err != nil || cfg.Redis.Addr != "flag:6379" {
		t.Errorf("--redis-url: %+v, %v", cfg.Redis, err)
	}
}

func TestParseFlagsInvalid(t *testing.T) {
	cases := map[string]struct {
		args []string
		want string
	}{
		"no bots":       {nil, "at least one bot required, see --bots"},
		"bad bots":      {[]string{"--bots", "nobody"}, `parse --bots: invalid bot spec "nobody", expected id:profile`},
		"bad mode":      {[]string{"--bots", "a:easy", "--mode", "solo"}, `--mode must be 'autonomous' or 'backfill', got "solo"`},
		"no redis":      {[]string{"--bots", "a:easy", "--mode", "backfill"}, "backfill mode requires --redis-url or $REDIS_URL"},
		"bad redis url": {[]string{"--bots", "a:easy", "--mode", "backfill", "--redis-url", "http://nope"}, "parse redis url:"},
	}
	for name, tc := range cases {
		_, err := ParseFlags(tc.args, noEnv, io.Discard)
		if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}

func TestParseBots(t *testing.T) {
	id := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	got, err := ParseBots(" bot_easy_1:easy , ," + id.String() + ": hard ")
	if err != nil {
		t.Fatal(err)
	}
	want := []BotSpec{{Username: "bot_easy_1", Profile: "easy"}, {ID: id, Profile: "hard"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got, err := ParseBots("  "); got != nil || err != nil {
		t.Errorf("empty: %v, %v", got, err)
	}
	for _, bad := range []string{"a", ":easy", "a:"} {
		if _, err := ParseBots(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestLabel(t *testing.T) {
	id := uuid.MustParse("abcdef01-2222-3333-4444-555555555555")
	if got := (BotSpec{ID: id}).Label(); got != "abcdef01" {
		t.Errorf("id label %q", got)
	}
	if got := (BotSpec{Username: "bot", ID: id}).Label(); got != "bot" {
		t.Errorf("username label %q", got)
	}
}

func TestResolveBots(t *testing.T) {
	byID := BotSpec{ID: uuid.New(), Profile: "hard"}
	known := uuid.New()
	specs := []BotSpec{{Username: "bot_a", Profile: "easy"}, byID, {Username: "human", Profile: "easy"}}

	var asked []string
	lookup := func(_ context.Context, dbURL string, names []string) (map[string]uuid.UUID, error) {
		if dbURL != "postgres://db" {
			t.Errorf("dbURL %q", dbURL)
		}
		asked = names
		return map[string]uuid.UUID{"bot_a": known}, nil
	}
	log, logs := quietLog()
	got, err := ResolveBots(context.Background(), log, specs, "postgres://db", lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := []BotSpec{{Username: "bot_a", ID: known, Profile: "easy"}, byID}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(asked, []string{"bot_a", "human"}) {
		t.Errorf("looked up %v", asked)
	}
	if !strings.Contains(logs.String(), "username=human") {
		t.Errorf("missing bot not logged: %s", logs.String())
	}
}

func TestResolveBotsWithoutLookup(t *testing.T) {
	specs := []BotSpec{{ID: uuid.New(), Profile: "easy"}}
	failing := func(context.Context, string, []string) (map[string]uuid.UUID, error) {
		t.Error("lookup called for UUID specs")
		return nil, nil
	}
	log, _ := quietLog()
	got, err := ResolveBots(context.Background(), log, specs, "", failing)
	if err != nil || !reflect.DeepEqual(got, specs) {
		t.Errorf("UUID specs: %+v, %v", got, err)
	}

	named := []BotSpec{{Username: "bot", Profile: "easy"}}
	if _, err := ResolveBots(context.Background(), log, named, "", failing); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("no DATABASE_URL: %v", err)
	}
	broken := func(context.Context, string, []string) (map[string]uuid.UUID, error) {
		return nil, errors.New("down")
	}
	if _, err := ResolveBots(context.Background(), log, named, "postgres://db", broken); err == nil || errors.Is(err, ErrNoDatabase) {
		t.Errorf("lookup failure: %v", err)
	}
}

func TestLookupBotIDsConnectError(t *testing.T) {
	if _, err := LookupBotIDs(context.Background(), "not a url", []string{"x"}); err == nil {
		t.Error("no error")
	}
}

func TestNewBotFactory(t *testing.T) {
	log, _ := quietLog()
	newBot := NewBotFactory(log, "http://localhost", "tictactoe", client.Options{AuthURL: "http://auth"})
	b, err := newBot(BotSpec{ID: uuid.New(), Profile: "easy"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*runner.Runner); !ok {
		t.Errorf("bot %T", b)
	}
	if _, err := newBot(BotSpec{ID: uuid.New(), Profile: "nope"}); err == nil || !strings.HasPrefix(err.Error(), "runner init:") {
		t.Errorf("unknown profile: %v", err)
	}
}

// fakeBot records how it was run.
type fakeBot struct {
	mu       sync.Mutex
	games    []int
	backfill []*redis.Client
	err      error
}

func (f *fakeBot) Run(_ context.Context, n int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.games = append(f.games, n)
	return f.err
}

func (f *fakeBot) RunBackfill(_ context.Context, rdb *redis.Client, _ asynq.RedisClientOpt) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.backfill = append(f.backfill, rdb)
	return f.err
}

func TestRunBots(t *testing.T) {
	ok := &fakeBot{}
	failing := &fakeBot{err: errors.New("boom")}
	bots := map[string]*fakeBot{"ok": ok, "failing": failing}
	factory := func(s BotSpec) (Bot, error) {
		if b, found := bots[s.Username]; found {
			return b, nil
		}
		return nil, errors.New("no such bot")
	}
	specs := []BotSpec{{Username: "ok"}, {Username: "failing"}, {Username: "broken"}}

	log, logs := quietLog()
	RunBots(context.Background(), log, Config{Mode: ModeAutonomous, Games: 3}, specs, factory, Backfill{})
	if !reflect.DeepEqual(ok.games, []int{3}) || !reflect.DeepEqual(failing.games, []int{3}) || ok.backfill != nil {
		t.Errorf("autonomous: %+v %+v", ok, failing)
	}
	for _, want := range []string{"bot init", "bot=broken", "runner exited with error", "bot=failing"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, logs.String())
		}
	}

	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	t.Cleanup(func() { _ = rdb.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	log, logs = quietLog()
	RunBots(ctx, log, Config{Mode: ModeBackfill, Games: 3}, specs[:2], factory, Backfill{Redis: rdb})
	if len(ok.backfill) != 1 || ok.backfill[0] != rdb || len(ok.games) != 1 {
		t.Errorf("backfill: %+v", ok)
	}
	// After the context ends, a bot's error is the shutdown, not a failure.
	if strings.Contains(logs.String(), "runner exited with error") {
		t.Errorf("error logged after shutdown:\n%s", logs.String())
	}
}
