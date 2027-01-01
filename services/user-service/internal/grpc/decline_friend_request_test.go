package grpc

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (m *mockStore) DeclineFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) error {
	m.declined = append(m.declined, [2]uuid.UUID{requesterID, addresseeID})
	return m.declineErr
}

// Declining through gRPC (the notification action) deletes the pending
// request for that exact pair.
func TestDeclineFriendRequest_Success(t *testing.T) {
	st := &mockStore{}
	s := NewServer(st, &mockPublisher{})
	requester, addressee := uuid.New(), uuid.New()

	_, err := s.DeclineFriendRequest(context.Background(), &userv1.DeclineFriendRequestRequest{
		RequesterId: requester.String(),
		AddresseeId: addressee.String(),
	})
	if err != nil {
		t.Fatalf("DeclineFriendRequest: %v", err)
	}
	if len(st.declined) != 1 || st.declined[0] != [2]uuid.UUID{requester, addressee} {
		t.Errorf("declined = %v, want [[%s %s]]", st.declined, requester, addressee)
	}
}

func TestDeclineFriendRequest_Errors(t *testing.T) {
	valid := uuid.NewString()
	for name, tc := range map[string]struct {
		requester, addressee string
		storeErr             error
		want                 codes.Code
	}{
		"invalid requester":  {"bad", valid, nil, codes.InvalidArgument},
		"invalid addressee":  {valid, "bad", nil, codes.InvalidArgument},
		"no pending request": {valid, uuid.NewString(), store.ErrNotFound, codes.NotFound},
		"store failure":      {valid, uuid.NewString(), errors.New("db down"), codes.Internal},
	} {
		t.Run(name, func(t *testing.T) {
			s := NewServer(&mockStore{declineErr: tc.storeErr}, &mockPublisher{})

			_, err := s.DeclineFriendRequest(context.Background(), &userv1.DeclineFriendRequestRequest{
				RequesterId: tc.requester,
				AddresseeId: tc.addressee,
			})
			if status.Code(err) != tc.want {
				t.Errorf("code = %s, want %s (err %v)", status.Code(err), tc.want, err)
			}
		})
	}
}
