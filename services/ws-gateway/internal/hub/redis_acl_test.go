package hub

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/services/ws-gateway/internal/consumer"
	"github.com/recess/services/ws-gateway/internal/presence"
	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

// One container serves the package; see testutil.Main.
func TestMain(m *testing.M) { testutil.Main(m) }

type disconnects struct{ revoked, broadcasts atomic.Int64 }

func (d *disconnects) DisconnectPlayer(uuid.UUID)          { d.revoked.Add(1) }
func (d *disconnects) DisconnectSession(uuid.UUID, string) { d.revoked.Add(1) }
func (d *disconnects) BroadcastAll([]byte)                 { d.broadcasts.Add(1) }

// ws-gateway's Redis traffic, run as the ws-gateway ACL user documented in
// shared/redis-keymap.md: room and player subscriptions and publishes
// through the hub, presence, and the service consumer fed by the
// auth-service and user-service users. The server must refuse nothing.
func TestGateway_RunsAsWSGatewayACLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("requires docker")
	}
	acl := testutil.NewACLRedis(t, "ws-gateway")
	auth := acl.AddUser(t, "auth-service")
	user := acl.AddUser(t, "user-service")
	rdb := acl.Client(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Hub: a room client and a player client get what is published to them.
	h := New(rdb)
	roomID, playerID := uuid.New(), uuid.New()
	rc := newTestClient(h, roomID, playerID, false)
	pc := newTestClient(h, uuid.Nil, playerID, false)
	h.SubscribeRoom(roomID, rc)
	h.SubscribePlayer(playerID, pc)
	ev := Event{Type: sharedws.EventType("acl_test"), Payload: map[string]string{"k": "v"}}
	deliver := func(what string, c *Client, publish func()) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		// Drop copies left by the previous step's retries, including any
		// still in flight.
		time.Sleep(200 * time.Millisecond)
		for len(c.send) > 0 {
			<-c.send
		}
		for {
			publish() // the subscription may still be starting: retry
			select {
			case <-c.send:
				return
			case <-time.After(100 * time.Millisecond):
			case <-deadline:
				t.Fatalf("%s: nothing delivered", what)
			}
		}
	}
	deliver("room", rc, func() { h.Publish(ctx, roomID, ev) })
	deliver("participants", rc, func() { h.PublishParticipants(ctx, roomID, ev) })
	deliver("player", pc, func() { h.PublishToPlayer(ctx, playerID, ev) })
	h.UnsubscribeRoom(roomID, rc)
	h.UnsubscribePlayer(playerID, pc)

	// Presence.
	ps := presence.New(rdb)
	if err := ps.Set(ctx, playerID, roomID, "acl"); err != nil {
		t.Fatalf("presence set: %v", err)
	}
	if on, err := ps.IsOnline(ctx, playerID); err != nil || !on {
		t.Fatalf("IsOnline = %v, %v", on, err)
	}
	if _, err := ps.ListOnline(ctx, []uuid.UUID{playerID, uuid.New()}); err != nil {
		t.Fatalf("ListOnline: %v", err)
	}
	if _, err := acl.Admin.ZScore(ctx, presence.OnlineSetKey, playerID.String()).Result(); err != nil {
		t.Fatalf("online set member after Set: %v", err)
	}
	if res, err := ps.Leave(ctx, playerID, roomID, "acl"); err != nil || !res.Offline {
		t.Fatalf("presence leave = %+v, %v; want offline", res, err)
	}
	if n, err := acl.Admin.ZCard(ctx, presence.OnlineSetKey).Result(); err != nil || n != 0 {
		t.Fatalf("online set after Leave = %d, %v; want 0", n, err)
	}

	// Service consumer: player.session.revoked from auth-service and
	// admin.broadcast.sent from user-service.
	d := &disconnects{}
	cons := consumer.New(rdb, d, d, slog.New(slog.DiscardHandler))
	go func() { _ = cons.Run(ctx) }()
	revoked, _ := json.Marshal(sharedevents.PlayerSessionRevoked{PlayerID: playerID.String()})
	broadcast, _ := json.Marshal(sharedevents.AdminBroadcastSent{Message: "hi"})
	authRdb, userRdb := auth.Client(t), user.Client(t)
	deadline := time.Now().Add(5 * time.Second)
	for d.revoked.Load() < 1 || d.broadcasts.Load() < 1 {
		if time.Now().After(deadline) {
			t.Fatalf("consumer handled revoked=%d broadcast=%d, want both", d.revoked.Load(), d.broadcasts.Load())
		}
		// Publish until both are handled: the subscription starts async.
		if err := authRdb.Publish(ctx, "player.session.revoked", revoked).Err(); err != nil {
			t.Fatalf("publish revoked: %v", err)
		}
		if err := userRdb.Publish(ctx, "admin.broadcast.sent", broadcast).Err(); err != nil {
			t.Fatalf("publish broadcast: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	cancel()

	acl.AssertNoDenials(t)
	auth.AssertNoDenials(t)
	user.AssertNoDenials(t)
}
