package main

import (
	"github.com/redis/go-redis/v9"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies notification-service cannot
// serve without. Postgres stores the notifications, and Redis carries the event
// consumer, the real-time push and the denylist. user-service is left out: it
// only executes friend-request actions, and the inbox keeps working without it.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(db health.Pinger, rdb redis.UniversalClient) []health.Check {
	return []health.Check{health.Postgres(db), health.Redis(rdb)}
}
