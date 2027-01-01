// Package revocation announces revoked refresh token families to the rest
// of the system: the session denylist (session:revoked:{sid}), which every
// service's auth middleware reads, and player.session.revoked, which makes
// ws-gateway close the affected sockets.
package revocation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedevents "github.com/recess/shared/events"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/tracing"
)

// ChannelSessionRevoked is the Pub/Sub channel ws-gateway subscribes to.
const ChannelSessionRevoked = sharedevents.ChannelPlayerSessionRevoked

// Announcer writes the denylist and publishes player.session.revoked.
type Announcer struct {
	rdb      *redis.Client
	denylist *middleware.RedisDenylist
}

// New returns an Announcer backed by rdb.
func New(rdb *redis.Client) *Announcer {
	return &Announcer{rdb: rdb, denylist: middleware.NewRedisDenylist(rdb)}
}

// SessionsRevoked denylists the families and publishes one
// player.session.revoked per family, so ws-gateway closes only the sockets
// opened with those families (logout, refresh token reuse).
func (a *Announcer) SessionsRevoked(ctx context.Context, playerID uuid.UUID, sessionIDs []uuid.UUID, reason string) error {
	sids := toStrings(sessionIDs)
	err := a.denylist.Revoke(ctx, sids...)
	for _, sid := range sids {
		err = errors.Join(err, a.publish(ctx, playerID, sid, reason))
	}
	return err
}

// PlayerBanned denylists the banned player's families and publishes a
// single player.session.revoked without session_id, which closes every
// socket of the player, whatever family it was opened with.
func (a *Announcer) PlayerBanned(ctx context.Context, playerID uuid.UUID, sessionIDs []uuid.UUID) error {
	err := a.denylist.Revoke(ctx, toStrings(sessionIDs)...)
	return errors.Join(err, a.publish(ctx, playerID, "", "banned"))
}

func (a *Announcer) publish(ctx context.Context, playerID uuid.UUID, sessionID, reason string) error {
	evt := sharedevents.PlayerSessionRevoked{
		Meta:      sharedevents.Meta{EventID: uuid.New().String(), Version: 1, Trace: tracing.Inject(ctx)},
		PlayerID:  playerID.String(),
		SessionID: sessionID,
		Reason:    reason,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal PlayerSessionRevoked: %w", err)
	}
	if err := a.rdb.Publish(ctx, ChannelSessionRevoked, data).Err(); err != nil {
		return fmt.Errorf("publish %s: %w", ChannelSessionRevoked, err)
	}
	return nil
}

func toStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
