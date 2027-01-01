package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/recess/services/user-service/internal/api"
	"github.com/recess/services/user-service/internal/audit"
	"github.com/recess/services/user-service/internal/consumer"
	usgrpc "github.com/recess/services/user-service/internal/grpc"
	"github.com/recess/services/user-service/internal/outbox"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/config"
	"github.com/recess/shared/events"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/profiling"
	userv1 "github.com/recess/shared/proto/user/v1"
	sharedredis "github.com/recess/shared/redis"
	"github.com/recess/shared/telemetry"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	// Blank imports wire the achievement registry via init(). Adding a new
	// game with achievements means adding one more line here.
	_ "github.com/recess/shared/achievements/games/tictactoe"
	_ "github.com/recess/shared/achievements/global"
)

func main() {
	health.ExitIfHealthcheck(config.Env("HTTP_ADDR", ":8082"))
	config.MustCheckTestMode()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "user-service")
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
	profiling.Start(ctx, config.LoadProfiling("127.0.0.1:6082"))

	verifier := sharedmw.MustTokenVerifier(config.MustJWTPublicKeys())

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

	// --- Asynq client (notification queue producer) --------------------------
	asynqClient := asynq.NewClient(asynqx.RedisOpt(rdb.Options()))
	defer func() { _ = asynqClient.Close() }()

	pub := api.NewPublisher(rdb, asynqClient)

	// --- Asynq server (queue "user": audit:record from other services) ------
	asynqRedis := asynqx.RedisOpt(rdb.Options())
	asynqInspector := asynq.NewInspector(asynqRedis)
	defer func() { _ = asynqInspector.Close() }()
	prometheus.MustRegister(asynqx.NewQueueCollector(asynqInspector, events.QueueUser))
	asynqSrv := asynq.NewServer(asynqRedis, asynq.Config{
		Concurrency: 4,
		Queues:      map[string]int{events.QueueUser: 1},
	})
	asynqMux := asynq.NewServeMux()
	asynqMux.Use(asynqx.Middleware())
	asynqMux.HandleFunc(events.TaskAuditRecord, audit.NewHandler(st, slog.Default()).HandleAuditRecord)
	go func() {
		if err := asynqSrv.Run(asynqMux); err != nil {
			slog.Error("asynq server error", "error", err)
		}
	}()

	// --- JSON Schema validation ----------------------------------------------
	schemaReg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		slog.Error("failed to compile JSON schemas", "error", err)
		panic(err)
	}

	// --- gRPC server ---------------------------------------------------------
	grpcAddr := config.Env("GRPC_ADDR", ":9082")
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
	)
	userv1.RegisterUserServiceServer(grpcServer, usgrpc.NewServer(st, pub))

	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", grpcAddr)
	if err != nil {
		slog.Error("failed to listen on gRPC addr", "addr", grpcAddr, "error", err)
		panic(err)
	}

	go func() {
		slog.Info("user-service gRPC listening", "addr", grpcAddr)
		if err := grpcServer.Serve(lis); err != nil {
			slog.Error("gRPC server error", "error", err)
			panic(err)
		}
	}()

	// --- Feature flags -------------------------------------------------------
	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	// --- Achievement consumer (started below) --------------------------------
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "user-service"
	}
	taskRelay := outbox.NewRelay(st, asynqClient, slog.Default())
	achievementConsumer := consumer.New(rdb, st, pub, taskRelay, slog.Default(), flags, hostname)

	// --- Dead-letter owners (admin dead-letter endpoints) --------------------
	dlOwners, closeDL := deadLetterOwners(achievementConsumer, asynqInspector)
	defer closeDL()

	// --- HTTP server ---------------------------------------------------------
	denylist := sharedmw.NewRedisDenylist(rdb)
	authMW := sharedmw.Require(verifier, denylist)
	router := api.NewRouter(st, pub, authMW, schemaReg, sharedmw.NewActorLimiter(rdb, serviceName),
		api.WithDeadLetterOwners(dlOwners...))
	// /readyz and the recess_ready gauges run the same checks.
	readyz := readyChecks(st, rdb)
	prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, readyz...))
	handler := newHandler(router, flags, verifier, denylist,
		health.Readiness(health.DefaultTimeout, readyz...))

	httpAddr := config.Env("HTTP_ADDR", ":8082")
	srv := &http.Server{
		Addr:              httpAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("user-service HTTP listening", "addr", httpAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server error", "error", err)
			panic(err)
		}
	}()

	// --- Achievement consumer ------------------------------------------------
	go taskRelay.Run(ctx, 5*time.Second, 24*time.Hour)
	go func() {
		if err := achievementConsumer.Run(ctx); err != nil {
			slog.Error("achievement consumer error", "error", err)
		}
	}()

	// --- Graceful shutdown ---------------------------------------------------
	<-ctx.Done()
	slog.Info("shutting down user-service...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP shutdown error", "error", err)
	}
	asynqSrv.Shutdown()
	grpcServer.GracefulStop()
}
