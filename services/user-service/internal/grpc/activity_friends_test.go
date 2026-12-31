package grpc

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type activityStore struct {
	mockStore
	friends, blocked []uuid.UUID
	err              error
	asked            uuid.UUID
}

func (m *activityStore) ListActivityFriends(_ context.Context, playerID uuid.UUID) ([]uuid.UUID, []uuid.UUID, error) {
	m.asked = playerID
	return m.friends, m.blocked, m.err
}

func TestListActivityFriends(t *testing.T) {
	me, friend, foe := uuid.New(), uuid.New(), uuid.New()
	st := &activityStore{friends: []uuid.UUID{friend}, blocked: []uuid.UUID{foe}}
	s := NewServer(st, &mockPublisher{})

	resp, err := s.ListActivityFriends(context.Background(), &userv1.ListActivityFriendsRequest{PlayerId: me.String()})
	if err != nil {
		t.Fatalf("ListActivityFriends: %v", err)
	}
	if st.asked != me {
		t.Fatalf("store asked for %s, want %s", st.asked, me)
	}
	if len(resp.FriendIds) != 1 || resp.FriendIds[0] != friend.String() {
		t.Fatalf("friend_ids = %v, want [%s]", resp.FriendIds, friend)
	}
	if len(resp.BlockedIds) != 1 || resp.BlockedIds[0] != foe.String() {
		t.Fatalf("blocked_ids = %v, want [%s]", resp.BlockedIds, foe)
	}
}

func TestListActivityFriends_Errors(t *testing.T) {
	s := NewServer(&activityStore{}, &mockPublisher{})
	_, err := s.ListActivityFriends(context.Background(), &userv1.ListActivityFriendsRequest{PlayerId: "nope"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid id: got %v, want InvalidArgument", err)
	}

	s = NewServer(&activityStore{err: errors.New("db down")}, &mockPublisher{})
	_, err = s.ListActivityFriends(context.Background(), &userv1.ListActivityFriendsRequest{PlayerId: uuid.NewString()})
	if status.Code(err) != codes.Internal {
		t.Fatalf("store error: got %v, want Internal", err)
	}
}
