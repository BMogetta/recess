package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies chat-service cannot
// serve without. Postgres stores the messages, and Redis carries the denylist, the
// rate limiter and the real-time fan-out. user-service is left out: it only
// answers DM permission checks, which fail closed while it is down, and room
// chat keeps working.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(db health.Pinger, rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Postgres(db), health.Redis(rdb)}
}
