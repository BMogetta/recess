package main

import (
	"log/slog"

	"github.com/hibiken/asynq"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/recess/services/user-service/internal/api"
	"github.com/recess/services/user-service/internal/consumer"
	"github.com/recess/shared/config"
	"github.com/recess/shared/deadletter"
	"github.com/recess/shared/deadletter/asynqarchive"
	"github.com/recess/shared/events"
	deadletterv1 "github.com/recess/shared/proto/deadletter/v1"
)

// remoteDeadLetterOwners are the services whose dead letters the admin view
// lists, each serving deadletter.v1 for its own consumer groups and queues.
// The addresses default to the in-cluster names.
var remoteDeadLetterOwners = []struct{ service, env, addr string }{
	{"auth-service", "AUTH_SERVICE_ADDR", "auth-service:9081"},
	{"game-server", "GAME_SERVER_DEADLETTER_ADDR", "game-server:9180"},
	{"match-service", "MATCH_SERVICE_ADDR", "match-service:9087"},
	{"notification-service", "NOTIFICATION_SERVICE_ADDR", "notification-service:9086"},
	{"rating-service", "RATING_SERVICE_DEADLETTER_ADDR", "rating-service:9185"},
}

// deadLetterOwners returns user-service's own dead letters (served in
// process) followed by a gRPC client per remote owner, and the func that
// closes those clients. Clients connect lazily, so an owner that is down
// only shows as unavailable in the admin view.
func deadLetterOwners(cons *consumer.Consumer, inspector *asynq.Inspector) ([]api.DeadLetterOwner, func()) {
	local := deadletter.NewServer(
		[]deadletter.StreamSource{cons.Worker()},
		[]deadletter.TaskQueue{asynqarchive.New(inspector, events.QueueUser)},
	)
	owners := []api.DeadLetterOwner{{Service: "user-service", Client: deadletter.LocalClient(local)}}
	var conns []*grpc.ClientConn
	for _, o := range remoteDeadLetterOwners {
		addr := config.Env(o.env, o.addr)
		conn, err := grpc.NewClient(addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		)
		if err != nil {
			// Only a malformed address fails here: leave that owner out.
			slog.Error("dead letters: bad owner address", "service", o.service, "addr", addr, "error", err)
			continue
		}
		conns = append(conns, conn)
		owners = append(owners, api.DeadLetterOwner{Service: o.service, Client: deadletterv1.NewDeadLetterServiceClient(conn)})
	}
	return owners, func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}
}
