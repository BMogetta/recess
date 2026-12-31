// Package userclient provides a gRPC client for user-service. game-server
// uses it to look up the avatars of the player lists it serves and the
// friends whose games a player may see.
//
// The client is initialized once at startup and injected into handlers
// that need it. All methods are safe for concurrent use.
package userclient

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/lobby"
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

// activityFriendsTimeout bounds one ListActivityFriends call; the friends
// panel polls, so a slow user-service only costs one empty refresh.
const activityFriendsTimeout = 2 * time.Second

// ListActivityFriends returns the friends whose games playerID may see and
// the players in a block with playerID. It matches lobby.FriendLookup.
func (c *Client) ListActivityFriends(ctx context.Context, playerID uuid.UUID) (lobby.ActivityFriends, error) {
	ctx, cancel := context.WithTimeout(ctx, activityFriendsTimeout)
	defer cancel()
	resp, err := c.client.ListActivityFriends(ctx, &userv1.ListActivityFriendsRequest{PlayerId: playerID.String()})
	if err != nil {
		return lobby.ActivityFriends{}, fmt.Errorf("userclient: list activity friends: %w", err)
	}
	friends, err := parseUUIDs(resp.FriendIds)
	if err != nil {
		return lobby.ActivityFriends{}, err
	}
	blocked, err := parseUUIDs(resp.BlockedIds)
	if err != nil {
		return lobby.ActivityFriends{}, err
	}
	return lobby.ActivityFriends{FriendIDs: friends, BlockedIDs: blocked}, nil
}

func parseUUIDs(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(raw))
	for i, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("userclient: invalid player id %q: %w", s, err)
		}
		out[i] = id
	}
	return out, nil
}
