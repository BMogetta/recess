package main

import (
	"context"
	"errors"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"github.com/recess/shared/health"
)

// errDraining fails readiness once shutdown has started.
var errDraining = errors.New("draining")

// readyChecks lists what /readyz probes: the dependencies ws-gateway cannot
// serve without. Redis carries the Pub/Sub fan-out, presence and the
// denylist, and every socket upgrade (room or player) asks user-service for
// a ban check and refuses the socket when it cannot answer. game-server is
// left out: only room sockets ask it, and while it is down the game itself
// is down too, so pulling this replica would only break player sockets.
// Unleash and the OTel exporter are optional and never fail readiness.
// draining reports a replica that received SIGTERM: it fails readiness so
// the reconnects its drain triggers are routed to other replicas.
func readyChecks(rdb redis.UniversalClient, userConn *grpc.ClientConn, draining func() bool) []health.Check {
	return []health.Check{
		{Name: "draining", Probe: func(context.Context) error {
			if draining() {
				return errDraining
			}
			return nil
		}},
		health.Redis(rdb),
		health.GRPC("user-service", userConn),
	}
}
