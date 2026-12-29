// Package social holds user-service operations shared by the HTTP API and the
// gRPC server, so both entry points produce the same state change and events.
package social

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/recess/services/user-service/internal/store"
)

// AcceptedPublisher publishes friendship.accepted.
type AcceptedPublisher interface {
	PublishFriendshipAccepted(ctx context.Context, f store.Friendship, addresseeUsername string)
}

// AcceptFriendRequest accepts a pending friend request and publishes
// friendship.accepted with the addressee's username. addresseeUsername may be
// empty (gRPC callers do not carry it); it is then read from the store.
// Returns store.ErrNotFound when there is no pending request.
func AcceptFriendRequest(ctx context.Context, st store.Store, pub AcceptedPublisher, requesterID, addresseeID uuid.UUID, addresseeUsername string) (store.Friendship, error) {
	f, err := st.AcceptFriendRequest(ctx, requesterID, addresseeID)
	if err != nil {
		return store.Friendship{}, err
	}
	if addresseeUsername == "" {
		profile, err := st.GetProfile(ctx, addresseeID)
		if err != nil {
			// The friendship is already accepted; still notify the requester
			// rather than fail the call over a display name.
			slog.WarnContext(ctx, "friendship accepted: addressee username lookup failed",
				"addressee_id", addresseeID, "error", err)
		} else {
			addresseeUsername = profile.Username
		}
	}
	pub.PublishFriendshipAccepted(ctx, f, addresseeUsername)
	return f, nil
}
