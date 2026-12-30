package main

import (
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies match-service
// cannot serve without. Redis holds the queue and the expiry tasks, joining
// the queue reads the player's MMR from rating-service, and accepting a
// match creates its room through game-server. Leaving or declining needs
// only Redis, so those requests also get 503 while a peer is down: the
// trade-off keeps a replica that cannot form matches out of the queue.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(rdb redis.UniversalClient, ratingConn, gameConn *grpc.ClientConn) []health.Check {
	return []health.Check{
		health.Redis(rdb),
		health.GRPC("rating-service", ratingConn),
		health.GRPC("game-server", gameConn),
	}
}
