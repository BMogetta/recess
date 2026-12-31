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

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/riandyrn/otelchi"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/recess/rating-service/internal/consumer"
	grpchandler "github.com/recess/rating-service/internal/grpc"
	httphandler "github.com/recess/rating-service/internal/handler"
	"github.com/recess/rating-service/internal/service"
	"github.com/recess/rating-service/internal/store"
	"github.com/recess/rating-service/internal/userclient"
	"github.com/recess/shared/config"
	"github.com/recess/shared/deadletter"
	"github.com/recess/shared/domain/rating"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	ratingv1 "github.com/recess/shared/proto/rating/v1"
	sharedredis "github.com/recess/shared/redis"
	"github.com/recess/shared/telemetry"
)

func main() {
	health.ExitIfHealthcheck(config.Env("HTTP_ADDR", ":8085"))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "rating-service")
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

	// ── Store (Postgres via pgxpool) ──────────────────────────────────────────
	st, err := store.New(ctx, config.MustEnv("DATABASE_URL"))
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		panic(err)
	}

	// ── Redis ─────────────────────────────────────────────────────────────────
	rdb := sharedredis.MustConnect(ctx, config.MustEnv("REDIS_URL"))
	defer func() { _ = rdb.Close() }()

	// ── Wire ──────────────────────────────────────────────────────────────────
	engine := rating.NewDefaultEngine()
	svc := service.New(st, engine, slog.Default())
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "rating-service"
	}
	cons := consumer.New(rdb, svc, slog.Default(), hostname)
	grpcH := grpchandler.New(st)

	// ── user-service client (leaderboard avatars) ─────────────────────────────
	userServiceAddr := config.Env("USER_SERVICE_ADDR", "user-service:9082")
	userClient, err := userclient.New(userServiceAddr)
	if err != nil {
		slog.Error("failed to create user-service client", "error", err)
		panic(err)
	}
	defer func() { _ = userClient.Close() }()

	// ── gRPC server ───────────────────────────────────────────────────────────
	grpcAddr := config.Env("GRPC_ADDR", ":9085")
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", grpcAddr)
	if err != nil {
		slog.Error("failed to listen on grpc addr", "addr", grpcAddr, "error", err)
		panic(err)
	}
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
	)
	ratingv1.RegisterRatingServiceServer(grpcServer, grpcH)
	// Dead letters of the game.session.finished group, for the admin tools
	// in user-service. Own port, apart from RatingService, so a network
	// policy can let only user-service reach it.
	if err := deadletter.Serve(ctx, config.Env("DEADLETTER_GRPC_ADDR", ":9185"),
		deadletter.NewServer([]deadletter.StreamSource{cons.Worker()}, nil),
		grpc.StatsHandler(otelgrpc.NewServerHandler())); err != nil {
		slog.Error("dead-letter gRPC", "error", err)
		panic(err)
	}
	if config.Env("ENV", "development") != "production" {
		reflection.Register(grpcServer)
	}

	go func() {
		slog.Info("gRPC listening", "addr", grpcAddr)
		if err := grpcServer.Serve(lis); err != nil {
			slog.Error("grpc serve error", "error", err)
			panic(err)
		}
	}()

	// ── Feature flags ─────────────────────────────────────────────────────────
	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	// ── HTTP server ───────────────────────────────────────────────────────────
	r := chi.NewRouter()
	r.Use(sharedmw.Recoverer)
	r.Use(otelchi.Middleware(serviceName, otelchi.WithChiRoutes(r)))
	r.Use(sharedmw.MaxBodySize(16 << 10)) // 16 KB
	r.Use(sharedmw.Maintenance(flags))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	r.Get("/metrics", promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{},
	).ServeHTTP)
	r.Method(http.MethodGet, health.Path, health.Readiness(health.DefaultTimeout, readyChecks(st, rdb)...))

	authMW := sharedmw.Require(sharedmw.MustTokenVerifier(config.MustJWTPublicKeys()), sharedmw.NewRedisDenylist(rdb))
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		httphandler.New(st, slog.Default(), userClient).RegisterRoutes(r)
	})

	addr := config.Env("HTTP_ADDR", ":8085")
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("rating-service listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			panic(err)
		}
	}()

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

	grpcServer.GracefulStop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("http shutdown error", "error", err)
	}
}
