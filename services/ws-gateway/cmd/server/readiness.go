package main

import (
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"github.com/recess/shared/health"
)

// readyChecks lists what /readyz probes: the dependencies ws-gateway cannot
// serve without. Redis carries the Pub/Sub fan-out, presence and the
// denylist, and every socket upgrade (room or player) asks user-service for
// a ban check and refuses the socket when it cannot answer. game-server is
// left out: only room sockets ask it, and while it is down the game itself
// is down too, so pulling this replica would only break player sockets.
// Unleash and the OTel exporter are optional and never fail readiness.
func readyChecks(rdb redis.UniversalClient, userConn *grpc.ClientConn) []health.Check {
	return []health.Check{health.Redis(rdb), health.GRPC("user-service", userConn)}
}
