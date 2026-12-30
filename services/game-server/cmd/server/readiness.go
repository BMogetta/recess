package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies game-server cannot
// serve without. Postgres stores rooms and sessions, and Redis carries the event
// stream, the WebSocket fan-out and the turn timers. user-service is left out:
// no request path waits on it.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(db health.Pinger, rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Postgres(db), health.Redis(rdb)}
}
