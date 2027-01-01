package main

import (
	"context"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/recess/services/chat-service/internal/api"
	"github.com/recess/services/chat-service/internal/gif"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/config"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/profiling"
	sharedredis "github.com/recess/shared/redis"
	"github.com/recess/shared/taskoutbox"
	"github.com/recess/shared/telemetry"
)

func main() {
	health.ExitIfHealthcheck(config.Env("HTTP_ADDR", ":8083"))
	config.MustCheckTestMode()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "chat-service")
	otlpEndpoint := config.Env("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317")

	shutdownTelemetry, err := telemetry.Setup(ctx, serviceName, otlpEndpoint)
	if err != nil {
		slog.Warn("telemetry setup failed, continuing without it", "error", err)
		shutdownTelemetry = func(_ context.Context) error { return nil }
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(shutdownCtx); err != nil {
			slog.Error("telemetry shutdown error", "error", err)
		}
	}()
	profiling.Start(ctx, config.LoadProfiling("127.0.0.1:6083"))

	verifier := sharedmw.MustTokenVerifier(config.MustJWTPublicKeys())

	// --- Database ------------------------------------------------------------
	// DATABASE_URL_FILE, when set, is re-read before each new connection
	// so a rotated credential needs no restart.
	db := config.LoadDatabase()
	st, err := store.New(ctx, db.URL, pgpool.WithDSNFile(db.URLFile))
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		panic(err)
	}
	defer st.Close()

	// --- Redis ---------------------------------------------------------------
	rdb := sharedredis.MustConnect(ctx, config.MustEnv("REDIS_URL"))
	defer func() { _ = rdb.Close() }()

	// --- JSON Schema validation ----------------------------------------------
	schemaReg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		slog.Error("failed to compile JSON schemas", "error", err)
		panic(err)
	}

	// --- gRPC client to user-service (DM permission, list avatars) ----------
	userServiceAddr := config.Env("USER_SERVICE_ADDR", "user-service:9082")
	userChecker, err := api.NewGRPCUserChecker(userServiceAddr)
	if err != nil {
		slog.Error("failed to connect to user-service gRPC", "addr", userServiceAddr, "error", err)
		panic(err)
	}
	defer func() { _ = userChecker.Close() }()

	// --- Feature flags -------------------------------------------------------
	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	// --- GIF search (GIPHY) ---------------------------------------------------
	// An empty GIPHY_API_KEY turns GIFs off. The key never leaves this
	// process: it is not logged, and GIPHY errors drop the request URL.
	gifs := gif.New(gif.Config{
		APIKey:       config.Env("GIPHY_API_KEY", ""),
		HourlyBudget: config.EnvInt("GIPHY_HOURLY_BUDGET", 90),
		CacheTTL:     time.Duration(config.EnvInt("GIPHY_CACHE_TTL_SECONDS", 3600)) * time.Second,
	}, rdb)
	slog.Info("gif search", "enabled", gifs.Enabled())

	// --- HTTP server ---------------------------------------------------------
	// --- Audit task outbox (audit:record → user-service) --------------------
	asynqClient := asynq.NewClient(asynqx.RedisOpt(rdb.Options()))
	defer func() { _ = asynqClient.Close() }()
	taskRelay := taskoutbox.NewRelay(st.TaskOutbox(), asynqClient, slog.Default())
	go taskRelay.Run(ctx, 5*time.Second, 24*time.Hour)

	denylist := sharedmw.NewRedisDenylist(rdb)
	authMW := sharedmw.Require(verifier, denylist)
	pub := api.NewPublisher(rdb)
	pub.SetTaskRelay(taskRelay)
	router := api.NewRouter(st, pub, authMW, schemaReg, serviceName, userChecker, flags, sharedmw.NewActorLimiter(rdb, serviceName), userChecker, gifs)
	// /readyz and the recess_ready gauges run the same checks.
	readyz := readyChecks(st, rdb)
	prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, readyz...))
	handler := newHandler(router, flags, verifier, denylist,
		health.Readiness(health.DefaultTimeout, readyz...))

	addr := config.Env("HTTP_ADDR", ":8083")
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("chat-service listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			panic(err)
		}
	}()

	// --- Graceful shutdown ---------------------------------------------------
	<-ctx.Done()
	slog.Info("shutting down chat-service...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP shutdown error", "error", err)
	}
}
