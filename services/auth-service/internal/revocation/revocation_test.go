package revocation

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

// Logout and refresh token reuse close only the revoked family's sockets:
// one event per family, each carrying its session_id.
func TestSessionsRevoked_DenylistsAndPublishesPerFamily(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	ctx := context.Background()
	sub := rdb.Subscribe(ctx, ChannelSessionRevoked)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}

	player, s1, s2 := uuid.New(), uuid.New(), uuid.New()
	if err := New(rdb).SessionsRevoked(ctx, player, []uuid.UUID{s1, s2}, "refresh_reuse"); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for range 2 {
		select {
		case msg := <-sub.Channel():
			var evt sharedevents.PlayerSessionRevoked
			if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
				t.Fatal(err)
			}
			if evt.PlayerID != player.String() || evt.Reason != "refresh_reuse" || evt.EventID == "" {
				t.Errorf("event = %+v", evt)
			}
			seen[evt.SessionID] = true
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for player.session.revoked")
		}
	}
	if !seen[s1.String()] || !seen[s2.String()] {
		t.Errorf("session ids published = %v, want %s and %s", seen, s1, s2)
	}
	dl := middleware.NewRedisDenylist(rdb)
	for _, sid := range []uuid.UUID{s1, s2} {
		if ok, err := dl.IsRevoked(ctx, sid.String()); err != nil || !ok {
			t.Errorf("%s not denylisted", sid)
		}
	}
}
