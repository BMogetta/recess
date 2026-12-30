package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: only Redis, which holds the queue
// and the expiry tasks. rating-service and game-server are not probed on
// purpose: making readiness depend on a downstream service takes this
// replica out of rotation when that peer is down, so leaving the queue or
// declining a match (Redis only) would also fail, and one outage would
// cascade into another. Joining and accepting fail per request instead.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Redis(rdb)}
}
