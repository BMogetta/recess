package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies user-service cannot
// serve without. Postgres stores profiles, friendships and moderation data, and Redis
// carries the denylist, the rate limiter and the outgoing events and tasks.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(db health.Pinger, rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Postgres(db), health.Redis(rdb)}
}
