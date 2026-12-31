package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/recess/auth-service/internal/cleanup"
	"github.com/recess/auth-service/internal/consumer"
	"github.com/recess/auth-service/internal/handler"
	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/auth-service/internal/keys"
	"github.com/recess/auth-service/internal/revocation"
	"github.com/recess/auth-service/internal/store"
	"github.com/recess/shared/config"
	"github.com/recess/shared/deadletter"
	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/health"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/profiling"
	sharedredis "github.com/recess/shared/redis"
	"github.com/recess/shared/telemetry"
)

func main() {
	health.ExitIfHealthcheck(config.Env("ADDR", ":8081"))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	serviceName := config.Env("OTEL_SERVICE_NAME", "auth-service")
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
	profiling.Start(ctx, config.LoadProfiling("127.0.0.1:6081"))

	authKeys := loadKeys()
	clientID, clientSecret, err := githubOAuth(handler.TestModeEnabled(), os.Getenv)
	if err != nil {
		slog.Error("invalid GitHub OAuth config", "error", err)
		os.Exit(1)
	}
	if clientID == "" {
		slog.Warn("GitHub OAuth is not configured, GitHub login is disabled (TEST_MODE)")
	}
	secure := config.Env("ENV", "production") != "development"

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

	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "auth-service"
	}
	announcer := revocation.New(rdb)
	cons := consumer.New(rdb, slog.Default(), st, announcer, hostname)
	consErr := make(chan error, 1)
	go func() {
		consErr <- cons.Run(ctx)
	}()

	// Dead letters of the player.banned group, for the admin tools in
	// user-service (deadletter.v1 over gRPC).
	dlSrv := deadletter.NewServer([]deadletter.StreamSource{cons.Worker()}, nil)
	if err := deadletter.Serve(ctx, config.Env("GRPC_ADDR", ":9081"), dlSrv); err != nil {
		slog.Error("dead-letter gRPC", "error", err)
		panic(err)
	}

	// Delete dead families and long-rotated refresh tokens hourly.
	go cleanup.Run(ctx, st, time.Hour, sharedmw.RefreshTTL, slog.Default())

	flags, err := featureflags.Init(config.LoadUnleash(serviceName))
	if err != nil {
		slog.Warn("feature flags init failed, using defaults", "error", err)
	}
	defer func() { _ = flags.Close() }()

	h := handler.New(st, announcer, clientID, clientSecret, authKeys, secure, flags)
	authMW := sharedmw.Require(authKeys.Verifier, sharedmw.NewRedisDenylist(rdb))

	schemaReg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		slog.Error("failed to compile JSON schemas", "error", err)
		panic(err)
	}
	r := newRouter(serviceName, h, authMW, schemaReg,
		health.Readiness(health.DefaultTimeout, readyChecks(st, rdb)...))

	addr := config.Env("ADDR", ":8081")
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("auth-service listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			panic(err)
		}
	}()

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

// loadKeys reads the signing key, the verification keys and the seed, and
// derives the per-purpose keys. It exits on any misconfiguration, including
// a signing key whose public half is missing from JWT_PUBLIC_KEYS: tokens
// this replica issued would then fail verification everywhere.
func loadKeys() handler.Keys {
	fail := func(msg string, err error) {
		slog.Error(msg, "error", err)
		os.Exit(1)
	}
	signer, err := authjwt.NewSigner(config.MustJWTSigningKey())
	if err != nil {
		fail("invalid signing key", err)
	}
	verifier := sharedmw.MustTokenVerifier(config.MustJWTPublicKeys())
	if !verifier.HasKey(signer.KID()) {
		slog.Error("JWT_SIGNING_KEY's public key is not listed in JWT_PUBLIC_KEYS", "kid", signer.KID())
		os.Exit(1)
	}
	derived, err := keys.Derive(config.MustAuthKeySeed())
	if err != nil {
		fail("invalid AUTH_KEY_SEED", err)
	}
	slog.Info("token keys loaded", "signing_kid", signer.KID(), "verification_keys", len(verifier.PublicKeys()))
	return handler.Keys{Signer: signer, Verifier: verifier, Refresh: derived.Refresh, OAuthState: derived.OAuthState}
}
