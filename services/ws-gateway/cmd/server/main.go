package main

import (
	"context"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/recess/services/ws-gateway/internal/consumer"
	"github.com/recess/services/ws-gateway/internal/handler"
	"github.com/recess/services/ws-gateway/internal/hub"
	"github.com/recess/services/ws-gateway/internal/presence"
	"github.com/recess/shared/config"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/profiling"
	gamev1 "github.com/recess/shared/proto/game/v1"
	userv1 "github.com/recess/shared/proto/user/v1"
	sharedredis "github.com/recess/shared/redis"
	"github.com/recess/shared/telemetry"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	health.ExitIfHealthcheck(config.Env("HTTP_ADDR", ":8084"))
	config.MustCheckTestMode()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "ws-gateway")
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
	profiling.Start(ctx, config.LoadProfiling("127.0.0.1:6084"))

	verifier := sharedmw.MustTokenVerifier(config.MustJWTPublicKeys())

	// --- Redis ---------------------------------------------------------------
	rdb := sharedredis.MustConnect(ctx, config.MustEnv("REDIS_URL"))
	defer func() { _ = rdb.Close() }()

	// --- user-service gRPC client --------------------------------------------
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

	// --- game-server gRPC client (IsParticipant) -----------------------------
	gameServerAddr := config.Env("GAME_SERVER_ADDR", "game-server:9080")
	gameConn, err := grpc.NewClient(gameServerAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		slog.Error("failed to connect to game-server", "error", err)
		panic(err)
	}
	defer func() { _ = gameConn.Close() }()
	gameClient := gamev1.NewGameServiceClient(gameConn)
	slog.Info("game-server gRPC connected", "addr", gameServerAddr)

	// --- Hub + presence ------------------------------------------------------
	h := hub.New(rdb)
	h.SetRoomAuthorizer(handler.RoomAuthorizer(gameClient))
	ps := presence.New(rdb)
	vis := presence.NewVisibilityCache(userClient, presence.DefaultVisibilityTTL, presence.DefaultVisibilityMaxEntries, slog.Default())

	// --- Event consumer (player.session.revoked) ------------------------------
	// The consumer outlives the signal: revocations must still close
	// sockets while the drain runs.
	consCtx, stopCons := context.WithCancel(context.Background())
	defer stopCons()
	cons := consumer.New(rdb, h, h, slog.Default())
	consErr := make(chan error, 1)
	go func() {
		consErr <- cons.Run(consCtx)
	}()

	// --- Feature flags -------------------------------------------------------
	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	// --- Router --------------------------------------------------------------
	authMW := sharedmw.Require(verifier, sharedmw.NewRedisDenylist(rdb))

	// /readyz and the recess_ready gauges run the same checks.
	readyz := readyChecks(rdb, userConn, h.Draining)
	prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, readyz...))
	r := newRouter(serviceName, flags,
		health.Readiness(health.DefaultTimeout, readyz...),
		authMW, routeHandlers{
			presence: handler.PresenceHandler(ps, vis),
			room:     handler.RoomHandler(h, ps, vis, userClient, gameClient),
			player:   handler.PlayerHandler(h, ps, vis, userClient, gameClient),
		})

	// --- HTTP server ---------------------------------------------------------
	addr := config.Env("HTTP_ADDR", ":8084")
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("ws-gateway listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			panic(err)
		}
	}()

	// --- Graceful shutdown ---------------------------------------------------
	select {
	case <-ctx.Done():
		slog.Info("shutting down ws-gateway...")
	case err := <-consErr:
		if err != nil {
			slog.Error("consumer exited", "error", err)
		}
	}

	// A second signal now kills the process instead of waiting for the drain.
	cancel()

	// Drain: fail readiness, refuse new sockets and close the open ones with
	// CloseServiceRestart spread over the window, so clients reconnect to
	// other replicas a few at a time. The pod's termination grace period
	// must cover the window plus 20s (drain linger, HTTP and telemetry shutdown).
	window := time.Duration(config.EnvInt("WS_DRAIN_WINDOW_SECONDS", 10)) * time.Second
	slog.Info("draining ws-gateway", "connections", h.ConnCount(), "window", window)
	h.Drain(context.Background(), window)
	slog.Info("ws-gateway drained", "connections", h.ConnCount())
	stopCons()

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP shutdown error", "error", err)
	}
}
