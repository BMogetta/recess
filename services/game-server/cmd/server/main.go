package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/recess/game-server/games"
	"github.com/recess/game-server/internal/bot"
	"github.com/recess/game-server/internal/domain/lobby"
	"github.com/recess/game-server/internal/domain/runtime"
	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/game-server/internal/platform/events"
	grpchandler "github.com/recess/game-server/internal/platform/grpc"
	"github.com/recess/game-server/internal/platform/ratelimit"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/game-server/internal/platform/userclient"
	"github.com/recess/game-server/internal/platform/ws"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/clientip"
	"github.com/recess/shared/config"
	"github.com/recess/shared/deadletter"
	"github.com/recess/shared/deadletter/asynqarchive"
	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/profiling"
	gamev1 "github.com/recess/shared/proto/game/v1"
	lobbyv1 "github.com/recess/shared/proto/lobby/v1"
	sharedredis "github.com/recess/shared/redis"
	"github.com/recess/shared/taskoutbox"
	"github.com/recess/shared/telemetry"

	// Game plugins: each package's init() registers both the engine
	// (games.Register) and the bot adapter (adapter.Register).
	_ "github.com/recess/game-server/games/borderwatch"
	_ "github.com/recess/game-server/games/bureaucracy"
	_ "github.com/recess/game-server/games/centralyard"
	_ "github.com/recess/game-server/games/containmentprotocol"
	_ "github.com/recess/game-server/games/forgedprovenance"
	_ "github.com/recess/game-server/games/rootaccess"
	_ "github.com/recess/game-server/games/tictactoe"
)

func main() {
	health.ExitIfHealthcheck(config.Env("ADDR", ":8080"))
	config.MustCheckTestMode()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "game-server")
	otlpEndpoint := config.Env("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317")
	userServiceAddr := config.Env("USER_SERVICE_ADDR", "user-service:9082")

	shutdownTelemetry, err := telemetry.Setup(ctx, serviceName, otlpEndpoint)
	if err != nil {
		slog.Warn("telemetry setup failed, continuing without it", "error", err)
		shutdownTelemetry = func(_ context.Context) error { return nil }
	}

	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(shutdownCtx); err != nil {
			slog.Warn("telemetry shutdown error", "error", err)
		}
	}()
	profiling.Start(ctx, config.LoadProfiling("127.0.0.1:6080"))

	// DATABASE_URL_FILE, when set, is re-read before each new connection
	// so a rotated credential needs no restart.
	db := config.LoadDatabase()
	st, err := store.New(ctx, db.URL, pgpool.WithDSNFile(db.URLFile))
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	rdb := sharedredis.Connect(ctx, config.Env("REDIS_URL", "redis://localhost:6379"))
	defer func() { _ = rdb.Close() }()

	userClient, err := userclient.New(userServiceAddr)
	if err != nil {
		slog.Error("failed to connect to user-service", "error", err)
		os.Exit(1)
	}
	defer func() { _ = userClient.Close() }()
	slog.Info("user-service gRPC connected", "addr", userServiceAddr)

	eventStore := events.New(rdb, st)

	reg := games.DefaultRegistry()
	lobbyService := lobby.New(st, reg,
		lobby.WithAvatars(userClient.GetAvatars),
		lobby.WithFriends(userClient.ListActivityFriends),
	)
	runtimeService := runtime.New(st, reg, eventStore, rdb, slog.Default())
	runtimeService.SetBotPacing(bot.LoadPacing())
	hub := ws.NewHubWithRedis(rdb)

	asynqRedis := asynqx.RedisOpt(rdb.Options())

	asynqClient := asynq.NewClient(asynqRedis)
	defer func() { _ = asynqClient.Close() }()
	asynqInspector := asynq.NewInspector(asynqRedis)
	defer func() { _ = asynqInspector.Close() }()
	prometheus.MustRegister(asynqx.NewQueueCollector(asynqInspector, sharedevents.QueueGame))

	timer := runtime.NewAsynqTimer(asynqClient, asynqInspector)
	runtimeService.SetTimer(timer)

	// audit:record tasks (force-close) go through task_outbox to user-service.
	taskRelay := taskoutbox.NewRelay(st.TaskOutbox(), asynqClient, slog.Default())
	runtimeService.SetTaskRelay(taskRelay)

	timerHandlers := runtime.NewTimerHandlers(runtimeService, hub, st, eventStore, timer, reg)

	// --- gRPC server (lobby.v1 + game.v1 for match-service) ------------------
	grpcAddr := config.Env("GRPC_ADDR", ":9080")
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", grpcAddr)
	if err != nil {
		slog.Error("failed to listen on grpc addr", "addr", grpcAddr, "error", err)
		os.Exit(1)
	}
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
	)
	lobbyv1.RegisterLobbyServiceServer(grpcServer, grpchandler.NewLobbyHandler(lobbyService, st))
	gamev1.RegisterGameServiceServer(grpcServer, grpchandler.NewGameHandler(lobbyService, runtimeService, st, hub))
	// Archived timer tasks of the game queue, for the admin tools in
	// user-service. Own port, apart from LobbyService and GameService, so a
	// network policy can let only user-service reach it.
	if err := deadletter.Serve(ctx, config.Env("DEADLETTER_GRPC_ADDR", ":9180"),
		deadletter.NewServer(nil, []deadletter.TaskQueue{asynqarchive.New(asynqInspector, sharedevents.QueueGame)}),
		grpc.StatsHandler(otelgrpc.NewServerHandler())); err != nil {
		slog.Error("dead-letter gRPC", "error", err)
		os.Exit(1)
	}
	if config.Env("ENV", "development") != "production" {
		reflection.Register(grpcServer)
	}

	go func() {
		slog.Info("gRPC listening", "addr", grpcAddr)
		if err := grpcServer.Serve(lis); err != nil {
			slog.Error("grpc serve error", "error", err)
			os.Exit(1)
		}
	}()

	timerHandlers.ReschedulePending(ctx)

	asynqSrv := asynq.NewServer(asynqRedis, asynq.Config{
		Concurrency: 10,
		Queues:      map[string]int{sharedevents.QueueGame: 1},
	})
	mux := asynq.NewServeMux()
	mux.Use(asynqx.Middleware())
	mux.HandleFunc(runtime.TypeTurnTimeout, timerHandlers.HandleTurnTimeout)
	mux.HandleFunc(runtime.TypeReadyTimeout, timerHandlers.HandleReadyTimeout)
	go func() {
		if err := asynqSrv.Run(mux); err != nil {
			slog.Error("asynq server error", "error", err)
		}
	}()
	// Bot turns run in goroutines, so the ones a restart cut short are gone.
	runtimeService.ResumeBotTurns(ctx, hub)

	testMode := config.Env("TEST_MODE", "false") == "true"

	// Without JWT_PUBLIC_KEYS, TEST_MODE runs with the API open (tests only).
	var verifier *sharedmw.TokenVerifier
	if config.Env(config.EnvJWTPublicKeys, "") != "" || !testMode {
		verifier = sharedmw.MustTokenVerifier(config.MustJWTPublicKeys())
	}

	// Global budget: per player for signed-in requests, per client address
	// otherwise. TRUSTED_PROXY_CIDRS lists the proxy networks whose
	// X-Forwarded-For entries are skipped (clientip.FromRequest).
	var limiter *ratelimit.Limiter
	if !testMode {
		trusted, err := clientip.ParseTrustedProxies(config.Env("TRUSTED_PROXY_CIDRS", clientip.DefaultTrustedProxies))
		if err != nil {
			slog.Error("invalid TRUSTED_PROXY_CIDRS", "error", err)
			os.Exit(1)
		}
		limiter = ratelimit.New(rdb, 100, time.Minute, ratelimit.ByCaller(verifier, trusted))
	}

	// Request validation stays on in TEST_MODE so e2e runs exercise it.
	schemaReg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		slog.Error("failed to compile JSON schemas", "error", err)
		os.Exit(1)
	}

	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	router := api.NewRouter(
		lobbyService,
		runtimeService,
		st,
		hub,
		verifier,
		eventStore,
		schemaReg,
		rdb,
		flags,
	)

	// /readyz and the recess_ready gauges run the same checks.
	readyz := readyChecks(st, rdb)
	prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, readyz...))
	handler := newHandler(router, limiter, flags, verifier, sharedmw.NewRedisDenylist(rdb),
		health.Readiness(health.DefaultTimeout, readyz...))

	addr := config.Env("ADDR", ":8080")
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("game-server listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	// --- Room reaper (orphan cleanup) ----------------------------------------
	reaperInterval := lobby.DefaultReaperInterval
	if raw := config.Env("ROOM_REAPER_INTERVAL", ""); raw != "" {
		if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			reaperInterval = time.Duration(secs) * time.Second
		}
	}
	go lobby.StartReaper(ctx, st, reaperInterval)

	// --- Event outbox relay ----------------------------------------------------
	// Retries game.session.finished events the post-commit publish missed.
	go runtimeService.RunOutboxRelay(ctx, 5*time.Second, 24*time.Hour)
	// Retries audit:record tasks the post-commit enqueue missed.
	go taskRelay.Run(ctx, 5*time.Second, 24*time.Hour)

	// --- Idle solo sessions ----------------------------------------------------
	// A solo session has no turn timer: one left without a move this long
	// is ended as a defeat (docs/architecture.md, "Solo rooms").
	go runtimeService.RunSoloIdleExpiry(ctx, hub, config.EnvDuration("SOLO_IDLE_EXPIRY", runtime.DefaultSoloIdleExpiry))

	<-ctx.Done()
	slog.Info("shutting down...")

	asynqSrv.Shutdown()
	grpcServer.GracefulStop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("http shutdown error", "error", err)
	}
}
