package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies rating-service cannot
// serve without. Postgres stores the ratings, and Redis carries the
// game.session.finished consumer and the denylist.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(db health.Pinger, rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Postgres(db), health.Redis(rdb)}
}
