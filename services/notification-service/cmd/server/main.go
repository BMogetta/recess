package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/recess/notification-service/internal/api"
	"github.com/recess/notification-service/internal/consumer"
	"github.com/recess/notification-service/internal/publisher"
	"github.com/recess/notification-service/internal/store"
	"github.com/recess/shared/config"
	"github.com/recess/shared/deadletter"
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
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	health.ExitIfHealthcheck(config.Env("HTTP_ADDR", ":8086"))
	config.MustCheckTestMode()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "notification-service")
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
	profiling.Start(ctx, config.LoadProfiling("127.0.0.1:6086"))

	// ── Store ─────────────────────────────────────────────────────────────────
	// DATABASE_URL_FILE, when set, is re-read before each new connection
	// so a rotated credential needs no restart.
	db := config.LoadDatabase()
	st, err := store.New(ctx, db.URL, pgpool.WithDSNFile(db.URLFile))
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		panic(err)
	}

	// ── Redis ─────────────────────────────────────────────────────────────────
	rdb := sharedredis.MustConnect(ctx, config.MustEnv("REDIS_URL"))
	defer func() { _ = rdb.Close() }()

	// ── user-service gRPC client ──────────────────────────────────────────────
	userServiceAddr := config.Env("USER_SERVICE_ADDR", "user-service:9082")
	userConn, err := grpc.NewClient(userServiceAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		slog.Error("failed to connect to user-service", "error", err)
		panic(err)
	}
	defer func() { _ = userConn.Close() }()
	userClient := userv1.NewUserServiceClient(userConn)
	slog.Info("user-service gRPC connected", "addr", userServiceAddr)

	// ── Wire ──────────────────────────────────────────────────────────────────
	log := slog.Default()
	pub := publisher.New(rdb, log)
	executor := api.NewGRPCExecutor(userClient)
	handler := api.New(st, pub, executor, log).WithLimiter(sharedmw.NewActorLimiter(rdb, serviceName))
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "notification-service"
	}
	cons := consumer.New(rdb, st, pub, log, hostname)

	// ── Feature flags ─────────────────────────────────────────────────────────
	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	// ── HTTP ──────────────────────────────────────────────────────────────────
	authMW := sharedmw.Require(sharedmw.MustTokenVerifier(config.MustJWTPublicKeys()), sharedmw.NewRedisDenylist(rdb))
	// /readyz and the recess_ready gauges run the same checks.
	readyz := readyChecks(st, rdb)
	prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, readyz...))
	r := newRouter(serviceName, flags, health.Readiness(health.DefaultTimeout, readyz...),
		authMW, handler)

	addr := config.Env("HTTP_ADDR", ":8086")
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("notification-service listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			panic(err)
		}
	}()

	// ── Dead letters (gRPC, called by user-service for the admin view) ───────
	dlSrv, closeDL := cons.DeadLetters()
	defer func() { _ = closeDL() }()
	if err := deadletter.Serve(ctx, config.Env("GRPC_ADDR", ":9086"), dlSrv,
		grpc.StatsHandler(otelgrpc.NewServerHandler())); err != nil {
		slog.Error("dead-letter gRPC", "error", err)
		panic(err)
	}

	// ── Consumer ──────────────────────────────────────────────────────────────
	consErr := make(chan error, 1)
	go func() {
		slog.Info("starting event consumer")
		consErr <- cons.Run(ctx)
	}()

	// ── Shutdown ──────────────────────────────────────────────────────────────
	select {
	case <-ctx.Done():
		slog.Info("shutting down...")
	case err := <-consErr:
		if err != nil {
			slog.Error("consumer exited", "error", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("http shutdown error", "error", err)
	}
}
