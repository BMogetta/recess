// Package userclient is rating-service's gRPC client for user-service. It
// only fetches avatars for the leaderboard; user-service owns them, so
// rating-service never reads its tables.
package userclient

import (
	"context"
	"fmt"

	"github.com/recess/shared/avatar"
	userv1 "github.com/recess/shared/proto/user/v1"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Client wraps the generated user-service client.
type Client struct {
	conn   *grpc.ClientConn
	client userv1.UserServiceClient
}

// New dials user-service at addr (host:port, e.g. "user-service:9082").
// Dialing is lazy: a user-service that is down only fails calls, never
// startup. The connection is not authenticated (internal network only).
func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("userclient: dial %s: %w", addr, err)
	}
	return &Client{conn: conn, client: userv1.NewUserServiceClient(conn)}, nil
}

// Close releases the connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Avatars returns the avatar specs of playerIDs in one call, bounded by
// avatar.LookupTimeout. It implements handler.AvatarSource.
func (c *Client) Avatars(ctx context.Context, playerIDs []string) (map[string]avatar.Spec, error) {
	return avatar.Lookup(ctx, c.client, playerIDs)
}
