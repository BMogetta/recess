package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/recess/auth-service/internal/cleanup"
	"github.com/recess/auth-service/internal/consumer"
	"github.com/recess/auth-service/internal/handler"
	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/auth-service/internal/keys"
	"github.com/recess/auth-service/internal/openbao"
	"github.com/recess/auth-service/internal/revocation"
	"github.com/recess/auth-service/internal/signerwatch"
	"github.com/recess/auth-service/internal/store"
	"github.com/recess/shared/clientip"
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
	config.MustCheckTestMode()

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

	authKeys := loadKeys(ctx)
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
	// Sessions record the visitor's address, read like game-server's rate
	// limit does (clientip.FromRequest).
	trusted, err := clientip.ParseTrustedProxies(config.Env("TRUSTED_PROXY_CIDRS", clientip.DefaultTrustedProxies))
	if err != nil {
		slog.Error("invalid TRUSTED_PROXY_CIDRS", "error", err)
		os.Exit(1)
	}
	h.SetTrustedProxies(trusted)
	authMW := sharedmw.Require(authKeys.Verifier, sharedmw.NewRedisDenylist(rdb))

	schemaReg, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		slog.Error("failed to compile JSON schemas", "error", err)
		panic(err)
	}
	// /readyz and the recess_ready gauges run the same checks.
	readyz := readyChecks(st, rdb)
	prometheus.MustRegister(health.NewCollector(health.DefaultTimeout, readyz...))
	r := newRouter(serviceName, h, authMW, schemaReg,
		health.Readiness(health.DefaultTimeout, readyz...))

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

// loadKeys reads the signer configuration, the verification keys and the
// seed, and derives the per-purpose keys. It exits on any misconfiguration,
// including a local signing key whose public half is missing from
// JWT_PUBLIC_KEYS: tokens this replica issued would then fail verification
// everywhere. The transit signer applies the same rule per key version
// (authjwt.TransitSigner).
func loadKeys(ctx context.Context) handler.Keys {
	fail := func(msg string, err error) {
		slog.ErrorContext(ctx, msg, "error", err)
		os.Exit(1)
	}
	verifier := sharedmw.MustTokenVerifier(config.MustJWTPublicKeys())
	derived, err := keys.Derive(config.MustAuthKeySeed())
	if err != nil {
		fail("invalid AUTH_KEY_SEED", err)
	}
	k := handler.Keys{Verifier: verifier, Refresh: derived.Refresh, OAuthState: derived.OAuthState}

	signerCfg := config.LoadTokenSigner()
	if signerCfg.Kind == config.SignerOpenBaoTransit {
		client, err := openbao.New(signerCfg.Transit)
		if err != nil {
			fail("invalid OpenBao configuration", err)
		}
		if strings.HasPrefix(signerCfg.Transit.Addr, "http://") {
			slog.WarnContext(ctx, "OPENBAO_ADDR is plain http: the OpenBao token crosses the network unencrypted; use https outside local development")
		}
		transit := authjwt.NewTransitSigner(client, signerCfg.Transit.Key, verifier)
		// OpenBao may not be up yet: the service starts and serves anyway.
		// OpenBao is not a readiness dependency; until the transit key can
		// sign, sign-in and refresh answer 503 signing_unavailable.
		if err := transit.Check(ctx); err != nil {
			slog.WarnContext(ctx, "OpenBao transit signer not usable yet", "error", err)
		}
		slog.InfoContext(ctx, "token keys loaded", "signer", config.SignerOpenBaoTransit,
			"transit_key", signerCfg.Transit.Key, "signing_kid", transit.KID(),
			"verification_keys", len(verifier.PublicKeys()))
		// The background check keeps recess_auth_signer_available current
		// without sign-in traffic (alert AuthTokenSignerUnavailable).
		signerwatch.Start(ctx, transit, signerCfg.Transit.CheckInterval, prometheus.DefaultRegisterer, slog.Default())
		k.Signer = transit
		return k
	}

	local, err := authjwt.NewLocalSigner(signerCfg.LocalKey)
	if err != nil {
		fail("invalid signing key", err)
	}
	if !verifier.HasKey(local.KID()) {
		slog.ErrorContext(ctx, "JWT_SIGNING_KEY's public key is not listed in JWT_PUBLIC_KEYS", "kid", local.KID())
		os.Exit(1)
	}
	slog.InfoContext(ctx, "token keys loaded", "signer", config.SignerLocal, "signing_kid", local.KID(),
		"verification_keys", len(verifier.PublicKeys()))
	k.Signer = local
	return k
}
