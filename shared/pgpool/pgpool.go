// Package pgpool builds pgx connection pools with OpenTelemetry tracing and
// pool metrics wired in, so every service that owns a Postgres schema gets
// the same DB spans and pool gauges.
package pgpool

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/config"
)

// Option adjusts a pool config before the pool is created.
type Option func(*pgxpool.Config)

// WithDSNFile makes the pool read the connection string in path before each
// new connection and log in with the user and password it holds, so a
// credential rotated into that file (a mounted Secret) takes effect without
// a restart. Open connections keep the credential they logged in with until
// the pool retires them (MaxConnLifetime, one hour by default), so a
// credential must stay valid that long after it is replaced. Host, port and
// database come from the connection string the pool was created with. An
// empty path does nothing, so callers can pass DatabaseConfig.URLFile as is.
func WithDSNFile(path string) Option {
	return func(cfg *pgxpool.Config) {
		if path == "" {
			return
		}
		prev := cfg.BeforeConnect
		cfg.BeforeConnect = func(ctx context.Context, cc *pgx.ConnConfig) error {
			if prev != nil {
				if err := prev(ctx, cc); err != nil {
					return err
				}
			}
			dsn, err := config.ReadDSNFile(path)
			if err != nil {
				return err
			}
			current, err := pgconn.ParseConfig(dsn)
			if err != nil {
				// pgconn's parse errors can quote the connection string;
				// keep the credential out of logs and returned errors.
				return fmt.Errorf("parse database url file %s: invalid connection string", path)
			}
			cc.User = current.User
			cc.Password = current.Password
			return nil
		}
	}
}

// New parses connStr, attaches the otelpgx tracer (one span per query,
// plus db.client.operation.duration metrics) and starts exporting pool
// statistics (pgxpool.* gauges and counters) through the global meter
// provider. It does not ping; callers keep their own readiness checks.
func New(ctx context.Context, connStr string, opts ...Option) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	return NewWithConfig(ctx, cfg, opts...)
}

// NewWithConfig is New for callers that tune the config first.
func NewWithConfig(ctx context.Context, cfg *pgxpool.Config, opts ...Option) (*pgxpool.Pool, error) {
	for _, opt := range opts {
		opt(cfg)
	}
	if cfg.ConnConfig.Tracer == nil {
		cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	// Pool metrics are best effort: a meter registration error must not
	// stop the service from serving.
	if err := otelpgx.RecordStats(pool); err != nil {
		slog.WarnContext(ctx, "pgpool: record pool stats", "error", err)
	}
	return pool, nil
}
