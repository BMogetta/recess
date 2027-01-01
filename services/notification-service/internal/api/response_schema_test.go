package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/notification-service/internal/store"
	"github.com/recess/shared/testutil"
)

// The notification list is validated against its schema from the real
// handler: empty, and with one notification of every type, read and acted on
// ones included.
func TestResponses_MatchSchemas(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	handler := newTestHandler(st, &stubPublisher{})
	path := "/api/v1/players/" + playerID.String() + "/notifications"

	testutil.CheckResponseSchema(t, "list_notifications.response", getAs(t, handler, path, playerID))

	now := time.Now().UTC()
	accepted, later := "accepted", now.Add(time.Hour)
	for _, typ := range []store.NotificationType{
		store.NotificationTypeFriendRequest,
		store.NotificationTypeFriendRequestAccepted,
		store.NotificationTypeRoomInvitation,
		store.NotificationTypeBanIssued,
		store.NotificationTypeAchievementUnlocked,
	} {
		id := uuid.New()
		st.notifications[id] = store.Notification{
			ID: id, PlayerID: playerID, Type: typ, Payload: json.RawMessage(`{"from_player_id":"x"}`),
			ReadAt: &now, ActionTaken: &accepted, ActionExpiresAt: &later, CreatedAt: now,
		}
	}
	testutil.CheckResponseSchema(t, "list_notifications.response", getAs(t, handler, path+"?include_read=true", playerID))
}
