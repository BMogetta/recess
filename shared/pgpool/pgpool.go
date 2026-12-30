// Package pgpool builds pgx connection pools with OpenTelemetry tracing and
// pool metrics wired in, so every service that owns a Postgres schema gets
// the same DB spans and pool gauges.
package pgpool

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New parses connStr, attaches the otelpgx tracer (one span per query,
// plus db.client.operation.duration metrics) and starts exporting pool
// statistics (pgxpool.* gauges and counters) through the global meter
// provider. It does not ping; callers keep their own readiness checks.
func New(ctx context.Context, connStr string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	return NewWithConfig(ctx, cfg)
}

// NewWithConfig is New for callers that tune the config first.
func NewWithConfig(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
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
