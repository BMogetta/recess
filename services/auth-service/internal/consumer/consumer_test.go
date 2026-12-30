package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/recess/auth-service/internal/revocation"
	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

type mockRevoker struct {
	revokedPlayers []uuid.UUID
	families       []uuid.UUID
	err            error
}

func (m *mockRevoker) RevokeAllFamilies(_ context.Context, playerID uuid.UUID, reason string) ([]uuid.UUID, error) {
	if reason != "banned" {
		return nil, errors.New("unexpected reason " + reason)
	}
	m.revokedPlayers = append(m.revokedPlayers, playerID)
	return m.families, m.err
}

func banPayload(t *testing.T, playerID uuid.UUID) []byte {
	t.Helper()
	payload, err := json.Marshal(sharedevents.PlayerBanned{
		Meta:     sharedevents.Meta{EventID: uuid.New().String(), Version: 1},
		PlayerID: playerID.String(),
		BanID:    uuid.New().String(),
		BannedBy: uuid.New().String(),
		Reason:   "toxic behavior",
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

// A ban revokes every family, denylists them and publishes one
// session.revoked without session_id (close every socket of the player).
func TestHandlePlayerBanned_RevokesDenylistsAndDisconnects(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	fam1, fam2 := uuid.New(), uuid.New()
	rev := &mockRevoker{families: []uuid.UUID{fam1, fam2}}
	cons := New(rdb, slog.Default(), rev, revocation.New(rdb), "test-consumer")
	ctx := context.Background()

	sub := rdb.Subscribe(ctx, revocation.ChannelSessionRevoked)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	playerID := uuid.New()
	if err := cons.handle(ctx, banPayload(t, playerID)); err != nil {
		t.Fatalf("handle: %v", err)
	}

	select {
	case msg := <-sub.Channel():
		var revoked sharedevents.PlayerSessionRevoked
		if err := json.Unmarshal([]byte(msg.Payload), &revoked); err != nil {
			t.Fatalf("unmarshal revoked: %v", err)
		}
		if revoked.PlayerID != playerID.String() || revoked.Reason != "banned" || revoked.SessionID != "" {
			t.Errorf("event = %+v, want player %s, reason banned, no session_id", revoked, playerID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for session revoked event")
	}

	if len(rev.revokedPlayers) != 1 || rev.revokedPlayers[0] != playerID {
		t.Errorf("expected revoker called with %s, got %v", playerID, rev.revokedPlayers)
	}
	dl := middleware.NewRedisDenylist(rdb)
	for _, sid := range []uuid.UUID{fam1, fam2} {
		if ok, err := dl.IsRevoked(ctx, sid.String()); err != nil || !ok {
			t.Errorf("family %s not denylisted (ok=%v err=%v)", sid, ok, err)
		}
	}
}

// A DB failure is returned so the stream redelivers the ban instead of
// leaving the families active.
func TestHandlePlayerBanned_RevokeErrorIsRetried(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	rev := &mockRevoker{err: errors.New("db down")}
	cons := New(rdb, slog.Default(), rev, revocation.New(rdb), "test-consumer")
	if err := cons.handle(context.Background(), banPayload(t, uuid.New())); err == nil {
		t.Fatal("expected an error so the event is redelivered")
	}
}

func TestHandlePlayerBanned_InvalidJSON(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	cons := New(rdb, slog.Default(), &mockRevoker{}, revocation.New(rdb), "test-consumer")

	if err := cons.handle(context.Background(), []byte("not json")); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestHandlePlayerBanned_InvalidPlayerID(t *testing.T) {
	rdb, _ := testutil.NewTestRedis(t)
	cons := New(rdb, slog.Default(), &mockRevoker{}, revocation.New(rdb), "test-consumer")

	evt := sharedevents.PlayerBanned{
		Meta:     sharedevents.Meta{EventID: uuid.New().String(), Version: 1},
		PlayerID: "not-a-uuid",
	}
	payload, _ := json.Marshal(evt)

	if err := cons.handle(context.Background(), payload); err == nil {
		t.Error("expected error for invalid player_id")
	}
}
