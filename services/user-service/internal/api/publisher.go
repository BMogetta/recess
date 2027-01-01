package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/events"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/streams"
	"github.com/recess/shared/tracing"
)

const (
	channelPlayerUnbanned = events.ChannelPlayerUnbanned
	channelSessionRevoked = events.ChannelPlayerSessionRevoked
	channelBroadcastSent  = events.ChannelAdminBroadcastSent

	// streamPlayerBanned is the Streams stream name. Migrated from Pub/Sub
	// in P3.6 Phase 2 so auth/match/notification can scale horizontally.
	streamPlayerBanned = events.StreamPlayerBanned

	// QueueNotification is the Asynq queue carrying notification-service
	// tasks (friendship.*, achievement.unlocked). Migrated from Pub/Sub
	// in P3.6 Phase 3b.
	QueueNotification = events.QueueNotification

	TaskFriendshipRequested = events.TaskFriendshipRequested
	TaskFriendshipAccepted  = events.TaskFriendshipAccepted
	TaskAchievementUnlocked = events.TaskAchievementUnlocked
)

// Publisher publishes user-service domain events. Routing per event:
//
//   - player.banned        → Streams (consumer groups: auth, match, notification)
//   - friendship.requested → Asynq queue "notification" (notification-service)
//   - friendship.accepted  → Asynq queue "notification" (notification-service)
//   - achievement.unlocked → users.task_outbox, then Asynq queue "notification"
//     (notification-service) via the outbox relay
//   - admin.broadcast.sent → Pub/Sub (ws-gateway; moves to Asynq in 3c)
//   - player.unbanned      → Pub/Sub (no consumer wired today)
//   - player.session.revoked → Pub/Sub (ws-gateway), after a role change,
//     together with the session denylist entries
type Publisher struct {
	rdb         *redis.Client
	producer    *streams.Producer
	asynqClient *asynq.Client
}

// redisClient is the publisher's Redis client, nil for a nil publisher.
func (p *Publisher) redisClient() *redis.Client {
	if p == nil {
		return nil
	}
	return p.rdb
}

func NewPublisher(rdb *redis.Client, asynqClient *asynq.Client) *Publisher {
	var prod *streams.Producer
	if rdb != nil {
		prod = streams.NewProducer(rdb)
	}
	return &Publisher{rdb: rdb, producer: prod, asynqClient: asynqClient}
}

func (p *Publisher) PublishPlayerBanned(ctx context.Context, ban store.Ban) {
	var expiresAt *string
	if ban.ExpiresAt != nil {
		s := ban.ExpiresAt.Format(time.RFC3339)
		expiresAt = &s
	}
	var reason string
	if ban.Reason != nil {
		reason = *ban.Reason
	}
	evt := events.PlayerBanned{
		Meta:      newMeta(),
		PlayerID:  ban.PlayerID.String(),
		BanID:     ban.ID.String(),
		BannedBy:  ban.BannedBy.String(),
		Reason:    reason,
		ExpiresAt: expiresAt,
	}
	if p.producer == nil {
		return
	}
	if _, err := p.producer.Publish(ctx, streamPlayerBanned, evt); err != nil {
		slog.ErrorContext(ctx, "failed to xadd player.banned", "error", err)
	}
}

func (p *Publisher) PublishPlayerUnbanned(ctx context.Context, banID, playerID, liftedBy uuid.UUID) {
	evt := events.PlayerUnbanned{
		Meta:     newPubSubMeta(ctx),
		PlayerID: playerID.String(),
		BanID:    banID.String(),
		LiftedBy: liftedBy.String(),
	}
	p.publish(ctx, channelPlayerUnbanned, evt)
}

// PublishSessionsRevoked denylists the revoked refresh token families, so
// every service refuses their access tokens at once, and publishes one
// player.session.revoked per family so ws-gateway closes its sockets. The
// families are already revoked in the database: a failure here is logged
// and only delays the effect until the access tokens expire.
func (p *Publisher) PublishSessionsRevoked(ctx context.Context, playerID uuid.UUID, sessionIDs []uuid.UUID, reason string) {
	if p.rdb == nil {
		return
	}
	sids := make([]string, len(sessionIDs))
	for i, id := range sessionIDs {
		sids[i] = id.String()
	}
	if err := sharedmw.NewRedisDenylist(p.rdb).Revoke(ctx, sids...); err != nil {
		slog.ErrorContext(ctx, "failed to denylist revoked sessions", "player_id", playerID, "error", err)
	}
	for _, sid := range sids {
		p.publish(ctx, channelSessionRevoked, events.PlayerSessionRevoked{
			Meta:      newPubSubMeta(ctx),
			PlayerID:  playerID.String(),
			SessionID: sid,
			Reason:    reason,
		})
	}
}

func (p *Publisher) PublishFriendshipRequested(ctx context.Context, requesterID, requesterUsername, addresseeID string) {
	evt := events.FriendshipRequested{
		Meta:              newMeta(),
		RequesterID:       requesterID,
		RequesterUsername: requesterUsername,
		AddresseeID:       addresseeID,
	}
	p.enqueue(ctx, TaskFriendshipRequested, evt)
}

func (p *Publisher) PublishFriendshipAccepted(ctx context.Context, f store.Friendship, addresseeUsername string) {
	evt := events.FriendshipAccepted{
		Meta:              newMeta(),
		RequesterID:       f.RequesterID.String(),
		AddresseeID:       f.AddresseeID.String(),
		AddresseeUsername: addresseeUsername,
	}
	p.enqueue(ctx, TaskFriendshipAccepted, evt)
}

// PublishBroadcast sends admin.broadcast.sent over Pub/Sub and returns the
// Redis error, so the caller can tell the admin the message never left.
// Pub/Sub delivers only to sockets connected right now: a player who
// connects later never sees the broadcast.
func (p *Publisher) PublishBroadcast(ctx context.Context, message, broadcastType, sentBy string) error {
	evt := events.AdminBroadcastSent{
		Meta:          newPubSubMeta(ctx),
		Message:       message,
		BroadcastType: broadcastType,
		SentBy:        sentBy,
	}
	b, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", channelBroadcastSent, err)
	}
	if p.rdb == nil {
		return errors.New("broadcast: no redis client")
	}
	if err := p.rdb.Publish(ctx, channelBroadcastSent, b).Err(); err != nil {
		return fmt.Errorf("publish %s: %w", channelBroadcastSent, err)
	}
	return nil
}

// AchievementUnlockedTask builds the achievement.unlocked task for the
// transactional outbox. It is not enqueued here: the caller writes it in the
// transaction that records the unlock and the outbox relay enqueues it, so a
// failed enqueue or a crash cannot lose the notification.
func (p *Publisher) AchievementUnlockedTask(playerID, achievementKey string, tier int, tierName string) (store.OutboxTask, error) {
	meta := newMeta()
	evt := events.AchievementUnlocked{
		Meta:           meta,
		PlayerID:       playerID,
		AchievementKey: achievementKey,
		Tier:           tier,
		TierName:       tierName,
	}
	b, err := json.Marshal(evt)
	if err != nil {
		return store.OutboxTask{}, fmt.Errorf("marshal achievement.unlocked: %w", err)
	}
	return store.OutboxTask{
		EventID:  uuid.MustParse(meta.EventID),
		TaskType: TaskAchievementUnlocked,
		Queue:    QueueNotification,
		Payload:  b,
	}, nil
}

func (p *Publisher) publish(ctx context.Context, channel string, evt any) {
	b, err := json.Marshal(evt)
	if err != nil {
		slog.ErrorContext(ctx, "failed to marshal event", "channel", channel, "error", err)
		return
	}
	if p.rdb == nil {
		return
	}
	if err := p.rdb.Publish(ctx, channel, b).Err(); err != nil {
		slog.ErrorContext(ctx, "failed to publish event", "channel", channel, "error", err)
	}
}

func (p *Publisher) enqueue(ctx context.Context, taskType string, evt any) {
	b, err := json.Marshal(evt)
	if err != nil {
		slog.ErrorContext(ctx, "failed to marshal event", "task_type", taskType, "error", err)
		return
	}
	if p.asynqClient == nil {
		return
	}
	task := asynqx.NewTask(ctx, taskType, b)
	if _, err := p.asynqClient.Enqueue(task,
		asynq.Queue(QueueNotification),
		asynq.MaxRetry(5),
		asynq.Retention(24*time.Hour),
	); err != nil {
		slog.ErrorContext(ctx, "failed to enqueue task", "task_type", taskType, "error", err)
	}
}

// newPubSubMeta is newMeta plus the caller's trace context. Pub/Sub has no
// side channel for it, so it rides in the event's Meta.
func newPubSubMeta(ctx context.Context) events.Meta {
	m := newMeta()
	m.Trace = tracing.Inject(ctx)
	return m
}

func newMeta() events.Meta {
	return events.Meta{
		EventID:    uuid.New().String(),
		OccurredAt: time.Now().UTC(),
		Version:    1,
	}
}
