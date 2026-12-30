package api

import (
	"context"
	"fmt"
	"time"

	"github.com/recess/shared/avatar"
	userv1 "github.com/recess/shared/proto/user/v1"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const dmPermissionTimeout = 2 * time.Second

// GRPCUserChecker implements UserChecker via gRPC calls to user-service.
type GRPCUserChecker struct {
	conn   *grpc.ClientConn
	client userv1.UserServiceClient
}

// NewGRPCUserChecker dials the user-service gRPC server and returns a checker.
// addr is host:port (e.g. "user-service:9082").
func NewGRPCUserChecker(addr string) (*GRPCUserChecker, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("user checker: dial %s: %w", addr, err)
	}
	return &GRPCUserChecker{
		conn:   conn,
		client: userv1.NewUserServiceClient(conn),
	}, nil
}

// Close releases the underlying gRPC connection.
func (c *GRPCUserChecker) Close() error {
	return c.conn.Close()
}

// Avatars implements AvatarSource with one GetAvatars call, bounded by
// avatar.LookupTimeout.
func (c *GRPCUserChecker) Avatars(ctx context.Context, playerIDs []string) (map[string]avatar.Spec, error) {
	return avatar.Lookup(ctx, c.client, playerIDs)
}

// CanSendDirectMessage asks user-service whether senderID may DM recipientID.
func (c *GRPCUserChecker) CanSendDirectMessage(ctx context.Context, senderID, recipientID string) (bool, string, error) {
	// Every DM waits on this call, so bound it instead of hanging on a stuck
	// user-service.
	ctx, cancel := context.WithTimeout(ctx, dmPermissionTimeout)
	defer cancel()
	resp, err := c.client.CanSendDirectMessage(ctx, &userv1.CanSendDirectMessageRequest{
		SenderId:    senderID,
		RecipientId: recipientID,
	})
	if err != nil {
		return false, "", fmt.Errorf("user checker: CanSendDirectMessage: %w", err)
	}
	return resp.Allowed, resp.Reason, nil
}
