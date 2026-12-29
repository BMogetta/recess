package social

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/services/user-service/internal/store"
)

type fakeStore struct {
	store.Store
	acceptErr  error
	username   string
	profileErr error
}

func (f *fakeStore) AcceptFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) (store.Friendship, error) {
	if f.acceptErr != nil {
		return store.Friendship{}, f.acceptErr
	}
	return store.Friendship{RequesterID: requesterID, AddresseeID: addresseeID, Status: store.FriendshipStatusAccepted}, nil
}

func (f *fakeStore) GetProfile(_ context.Context, playerID uuid.UUID) (store.PlayerProfile, error) {
	if f.profileErr != nil {
		return store.PlayerProfile{}, f.profileErr
	}
	return store.PlayerProfile{PlayerID: playerID, Username: f.username}, nil
}

type fakePublisher struct {
	calls    int
	f        store.Friendship
	username string
}

func (p *fakePublisher) PublishFriendshipAccepted(_ context.Context, f store.Friendship, username string) {
	p.calls++
	p.f = f
	p.username = username
}

func TestAcceptFriendRequest_UsesGivenUsername(t *testing.T) {
	st := &fakeStore{username: "from-store"}
	pub := &fakePublisher{}
	requester, addressee := uuid.New(), uuid.New()

	if _, err := AcceptFriendRequest(context.Background(), st, pub, requester, addressee, "bob"); err != nil {
		t.Fatal(err)
	}
	if pub.calls != 1 || pub.username != "bob" {
		t.Fatalf("expected one publish with username bob, got %d calls, username %q", pub.calls, pub.username)
	}
	if pub.f.RequesterID != requester || pub.f.AddresseeID != addressee {
		t.Errorf("published friendship has wrong ids: %+v", pub.f)
	}
}

func TestAcceptFriendRequest_LooksUpMissingUsername(t *testing.T) {
	st := &fakeStore{username: "bob"}
	pub := &fakePublisher{}

	if _, err := AcceptFriendRequest(context.Background(), st, pub, uuid.New(), uuid.New(), ""); err != nil {
		t.Fatal(err)
	}
	if pub.username != "bob" {
		t.Errorf("expected username looked up from store, got %q", pub.username)
	}
}

func TestAcceptFriendRequest_LookupFailureStillPublishes(t *testing.T) {
	st := &fakeStore{profileErr: errors.New("db down")}
	pub := &fakePublisher{}

	if _, err := AcceptFriendRequest(context.Background(), st, pub, uuid.New(), uuid.New(), ""); err != nil {
		t.Fatal(err)
	}
	if pub.calls != 1 {
		t.Errorf("expected publish despite lookup failure, got %d", pub.calls)
	}
}

func TestAcceptFriendRequest_NotFoundDoesNotPublish(t *testing.T) {
	st := &fakeStore{acceptErr: store.ErrNotFound}
	pub := &fakePublisher{}

	_, err := AcceptFriendRequest(context.Background(), st, pub, uuid.New(), uuid.New(), "bob")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if pub.calls != 0 {
		t.Errorf("published %d events for a missing request", pub.calls)
	}
}
