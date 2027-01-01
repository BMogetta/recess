package api

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc"
)

// fakeUserClient records the friend request RPCs; other methods panic.
type fakeUserClient struct {
	userv1.UserServiceClient
	accepted *userv1.AcceptFriendRequestRequest
	declined *userv1.DeclineFriendRequestRequest
	err      error
}

func (c *fakeUserClient) AcceptFriendRequest(_ context.Context, in *userv1.AcceptFriendRequestRequest, _ ...grpc.CallOption) (*userv1.AcceptFriendRequestResponse, error) {
	c.accepted = in
	return &userv1.AcceptFriendRequestResponse{}, c.err
}

func (c *fakeUserClient) DeclineFriendRequest(_ context.Context, in *userv1.DeclineFriendRequestRequest, _ ...grpc.CallOption) (*userv1.DeclineFriendRequestResponse, error) {
	c.declined = in
	return &userv1.DeclineFriendRequestResponse{}, c.err
}

func TestGRPCExecutorFriendRequests(t *testing.T) {
	requester, addressee := uuid.New(), uuid.New()
	c := &fakeUserClient{}
	ex := NewGRPCExecutor(c)

	if err := ex.AcceptFriendRequest(context.Background(), requester, addressee); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if err := ex.DeclineFriendRequest(context.Background(), requester, addressee); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if c.accepted.GetRequesterId() != requester.String() || c.accepted.GetAddresseeId() != addressee.String() {
		t.Errorf("accept request = %+v", c.accepted)
	}
	if c.declined.GetRequesterId() != requester.String() || c.declined.GetAddresseeId() != addressee.String() {
		t.Errorf("decline request = %+v", c.declined)
	}
}

func TestGRPCExecutorFriendRequestErrors(t *testing.T) {
	boom := errors.New("boom")
	ex := NewGRPCExecutor(&fakeUserClient{err: boom})

	if err := ex.AcceptFriendRequest(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, boom) {
		t.Errorf("accept err = %v, want wrapped boom", err)
	}
	if err := ex.DeclineFriendRequest(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, boom) {
		t.Errorf("decline err = %v, want wrapped boom", err)
	}
}
