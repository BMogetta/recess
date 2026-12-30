// Package cleanup periodically deletes refresh token rows that can no longer
// be used: every refresh adds one refresh_tokens row and every sign-in (bot
// logins included) one player_sessions family, and nothing else removes them.
package cleanup

import (
	"context"
	"log/slog"
	"time"
)

// Pruner deletes dead families and rotated refresh tokens older than
// retention, returning how many of each it deleted.
type Pruner interface {
	PruneSessions(ctx context.Context, retention time.Duration) (families, tokens int64, err error)
}

// Run prunes once at start and then every interval until ctx is done. A
// failed pass is logged and retried at the next tick. Running it on every
// replica is safe: the deletes are idempotent.
func Run(ctx context.Context, p Pruner, interval, retention time.Duration, log *slog.Logger) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		families, tokens, err := p.PruneSessions(ctx, retention)
		switch {
		case err != nil && ctx.Err() == nil:
			log.ErrorContext(ctx, "auth: prune sessions", "error", err)
		case err == nil && families+tokens > 0:
			log.InfoContext(ctx, "auth: pruned sessions", "families", families, "refresh_tokens", tokens)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
