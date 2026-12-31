// Package userclient provides a gRPC client for user-service. game-server
// uses it to look up the avatars of the player lists it serves.
//
// The client is initialized once at startup and injected into handlers
// that need it. All methods are safe for concurrent use.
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

// Client wraps the generated gRPC client with higher-level methods.
type Client struct {
	conn   *grpc.ClientConn
	client userv1.UserServiceClient
}

// New dials the user-service gRPC server and returns a Client.
// addr is the host:port of the user-service gRPC server (e.g. "user-service:9082").
// The connection is not authenticated — internal network only.
func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("userclient: dial %s: %w", addr, err)
	}
	return &Client{
		conn:   conn,
		client: userv1.NewUserServiceClient(conn),
	}, nil
}

// Close releases the underlying gRPC connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// GetAvatars returns the avatar specs of playerIDs in one call, bounded by
// avatar.LookupTimeout. It matches lobby.AvatarLookup.
func (c *Client) GetAvatars(ctx context.Context, playerIDs []string) (map[string]avatar.Spec, error) {
	return avatar.Lookup(ctx, c.client, playerIDs)
}
