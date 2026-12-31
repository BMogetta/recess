// Package consumer reads events that trigger notification creation.
//
// Two transports run concurrently:
//
//   - Streams (player.banned). Migrated in P3.6 Phase 2 because three
//     services consume this event (auth, match, notification); Streams
//     consumer groups give natural fan-out without re-publishing.
//
//   - Asynq (friendship.requested, friendship.accepted, achievement.unlocked).
//     Migrated in P3.6 Phase 3b — these are point-to-point (only
//     notification-service consumes them), so a task queue with built-in
//     retry/DLQ/observability is the right fit.
package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"

	"github.com/recess/notification-service/internal/store"
	"github.com/recess/shared/asynqx"
	"github.com/recess/shared/deadletter"
	"github.com/recess/shared/deadletter/asynqarchive"
	"github.com/recess/shared/events"
	"github.com/recess/shared/streams"
	sharedws "github.com/recess/shared/ws"
)

const (
	streamPlayerBanned = "player.banned"
	consumerGroup      = "notification-service"

	queueNotification = "notification"

	taskFriendshipRequested = "notification:friendship-requested"
	taskFriendshipAccepted  = "notification:friendship-accepted"
	taskAchievementUnlocked = "notification:achievement-unlocked"
)

// NotificationCreator persists notifications. Implemented by *store.Store.
type NotificationCreator interface {
	Create(ctx context.Context, p store.CreateParams) (store.Notification, error)
}

// Publisher is the interface used to deliver real-time WS events.
type Publisher interface {
	PublishToPlayer(ctx context.Context, playerID uuid.UUID, event sharedws.Event)
}

// Consumer drives notification creation off both Streams (player.banned)
// and Asynq (friendship.*, achievement.unlocked).
type Consumer struct {
	rdb        *redis.Client
	store      NotificationCreator
	pub        Publisher
	log        *slog.Logger
	banWorker  *streams.Worker
	asynqOpts  asynq.RedisClientOpt
	asynqReady bool
}

func New(rdb *redis.Client, st NotificationCreator, pub Publisher, log *slog.Logger, consumerName string) *Consumer {
	c := &Consumer{rdb: rdb, store: st, pub: pub, log: log}
	if rdb != nil {
		c.banWorker = streams.NewWorker(
			rdb,
			streamPlayerBanned,
			consumerGroup,
			consumerName,
			c.handlePlayerBanned,
			streams.WithLogger(log),
		)
		c.asynqOpts = asynq.RedisClientOpt{
			Addr:     rdb.Options().Addr,
			Password: rdb.Options().Password,
			DB:       rdb.Options().DB,
		}
		c.asynqReady = true
	}
	return c
}

// DeadLetters returns the dead-letter server for the player.banned group and
// the notification queue (shared/deadletter), and the func that closes its
// Asynq inspector.
func (c *Consumer) DeadLetters() (*deadletter.Server, func() error) {
	inspector := asynq.NewInspector(c.asynqOpts)
	srv := deadletter.NewServer(
		[]deadletter.StreamSource{c.banWorker},
		[]deadletter.TaskQueue{asynqarchive.New(inspector, queueNotification)},
	)
	return srv, inspector.Close
}

// Run blocks until ctx is cancelled. Launches the player.banned Streams worker
// and the notification-queue Asynq server concurrently.
func (c *Consumer) Run(ctx context.Context) error {
	if !c.asynqReady {
		// Tests that pass nil rdb only exercise the per-handler logic.
		return nil
	}

	inspector := asynq.NewInspector(c.asynqOpts)
	collector := asynqx.NewQueueCollector(inspector, queueNotification)
	registerQueueCollector(c.log, collector)
	defer func() {
		prometheus.Unregister(collector)
		_ = inspector.Close()
	}()

	mux := asynq.NewServeMux()
	mux.Use(asynqx.Middleware())
	mux.HandleFunc(taskFriendshipRequested, c.handleFriendshipRequested)
	mux.HandleFunc(taskFriendshipAccepted, c.handleFriendshipAccepted)
	mux.HandleFunc(taskAchievementUnlocked, c.handleAchievementUnlocked)

	srv := asynq.NewServer(c.asynqOpts, asynq.Config{
		Queues:      map[string]int{queueNotification: 1},
		Concurrency: 5,
		Logger:      asynqSlogAdapter{log: c.log},
	})

	c.log.InfoContext(ctx, "notification consumer starting",
		"stream", streamPlayerBanned,
		"group", consumerGroup,
		"queue", queueNotification,
	)

	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := c.banWorker.Run(ctx); err != nil {
			errCh <- fmt.Errorf("ban worker: %w", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := srv.Run(mux); err != nil {
			errCh <- fmt.Errorf("asynq server: %w", err)
		}
	}()

	<-ctx.Done()
	srv.Shutdown()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Consumer) handleFriendshipRequested(ctx context.Context, task *asynq.Task) error {
	var evt events.FriendshipRequested
	if err := json.Unmarshal(task.Payload(), &evt); err != nil {
		return fmt.Errorf("unmarshal FriendshipRequested: %w", err)
	}

	addresseeID, err := uuid.Parse(evt.AddresseeID)
	if err != nil {
		return fmt.Errorf("invalid addressee_id: %w", err)
	}

	p := store.PayloadFriendRequest{
		FromPlayerID: evt.RequesterID,
		FromUsername: evt.RequesterUsername,
	}
	payloadJSON, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("marshal PayloadFriendRequest: %w", err)
	}

	expires := time.Now().Add(7 * 24 * time.Hour)
	n, err := c.store.Create(ctx, store.CreateParams{
		PlayerID:        addresseeID,
		Type:            store.NotificationTypeFriendRequest,
		Payload:         payloadJSON,
		ActionExpiresAt: &expires,
		SourceEventID:   parseSourceEventID(evt.EventID),
	})
	if err != nil {
		if errors.Is(err, store.ErrDuplicateNotification) {
			c.log.InfoContext(ctx, "friend_request notification already exists, skipping", "event_id", evt.EventID)
			return nil
		}
		return fmt.Errorf("create friend_request notification: %w", err)
	}

	c.pub.PublishToPlayer(ctx, addresseeID, sharedws.Event{
		Type:    sharedws.EventNotificationReceived,
		Payload: n,
	})

	c.log.DebugContext(ctx, "sent friend_request notification",
		"event_id", evt.EventID,
		"requester_id", evt.RequesterID,
		"addressee_id", addresseeID,
	)
	return nil
}

func (c *Consumer) handleFriendshipAccepted(ctx context.Context, task *asynq.Task) error {
	var evt events.FriendshipAccepted
	if err := json.Unmarshal(task.Payload(), &evt); err != nil {
		return fmt.Errorf("unmarshal FriendshipAccepted: %w", err)
	}

	requesterID, err := uuid.Parse(evt.RequesterID)
	if err != nil {
		return fmt.Errorf("invalid requester_id: %w", err)
	}
	addresseeID, err := uuid.Parse(evt.AddresseeID)
	if err != nil {
		return fmt.Errorf("invalid addressee_id: %w", err)
	}

	p := store.PayloadFriendRequestAccepted{
		FromPlayerID: addresseeID.String(),
		FromUsername: evt.AddresseeUsername,
	}
	payloadJSON, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("marshal PayloadFriendRequestAccepted: %w", err)
	}

	n, err := c.store.Create(ctx, store.CreateParams{
		PlayerID:      requesterID,
		Type:          store.NotificationTypeFriendRequestAccepted,
		Payload:       payloadJSON,
		SourceEventID: parseSourceEventID(evt.EventID),
	})
	if err != nil {
		if errors.Is(err, store.ErrDuplicateNotification) {
			c.log.InfoContext(ctx, "friend_request_accepted notification already exists, skipping", "event_id", evt.EventID)
			return nil
		}
		return fmt.Errorf("create friend_request_accepted notification: %w", err)
	}

	c.pub.PublishToPlayer(ctx, requesterID, sharedws.Event{
		Type:    sharedws.EventNotificationReceived,
		Payload: n,
	})

	c.log.DebugContext(ctx, "sent friend_request_accepted notification",
		"event_id", evt.EventID,
		"requester_id", requesterID,
		"addressee_id", addresseeID,
	)
	return nil
}

func (c *Consumer) handlePlayerBanned(ctx context.Context, payload []byte) error {
	var evt events.PlayerBanned
	if err := json.Unmarshal(payload, &evt); err != nil {
		return fmt.Errorf("unmarshal PlayerBanned: %w", err)
	}

	playerID, err := uuid.Parse(evt.PlayerID)
	if err != nil {
		return fmt.Errorf("invalid player_id: %w", err)
	}

	var expiresAt time.Time
	var durationSecs int
	if evt.ExpiresAt != nil {
		expiresAt, err = time.Parse(time.RFC3339, *evt.ExpiresAt)
		if err != nil {
			return fmt.Errorf("parse expires_at: %w", err)
		}
		durationSecs = int(time.Until(expiresAt).Seconds())
	}

	p := store.PayloadBanIssued{
		Reason:       store.BanReason(evt.Reason),
		DurationSecs: durationSecs,
		ExpiresAt:    expiresAt,
	}
	payloadJSON, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("marshal PayloadBanIssued: %w", err)
	}

	n, err := c.store.Create(ctx, store.CreateParams{
		PlayerID:      playerID,
		Type:          store.NotificationTypeBanIssued,
		Payload:       payloadJSON,
		SourceEventID: parseSourceEventID(evt.EventID),
	})
	if err != nil {
		if errors.Is(err, store.ErrDuplicateNotification) {
			c.log.InfoContext(ctx, "ban_issued notification already exists, skipping", "event_id", evt.EventID)
			return nil
		}
		return fmt.Errorf("create ban_issued notification: %w", err)
	}

	c.pub.PublishToPlayer(ctx, playerID, sharedws.Event{
		Type:    sharedws.EventNotificationReceived,
		Payload: n,
	})

	c.log.DebugContext(ctx, "sent ban_issued notification",
		"event_id", evt.EventID,
		"player_id", playerID,
		"reason", evt.Reason,
	)
	return nil
}

func (c *Consumer) handleAchievementUnlocked(ctx context.Context, task *asynq.Task) error {
	var evt events.AchievementUnlocked
	if err := json.Unmarshal(task.Payload(), &evt); err != nil {
		return fmt.Errorf("unmarshal AchievementUnlocked: %w", err)
	}

	playerID, err := uuid.Parse(evt.PlayerID)
	if err != nil {
		return fmt.Errorf("invalid player_id: %w", err)
	}

	p := store.PayloadAchievementUnlocked{
		AchievementKey: evt.AchievementKey,
		Tier:           evt.Tier,
		TierName:       evt.TierName,
	}
	payloadJSON, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("marshal PayloadAchievementUnlocked: %w", err)
	}

	n, err := c.store.Create(ctx, store.CreateParams{
		PlayerID:      playerID,
		Type:          store.NotificationTypeAchievementUnlocked,
		Payload:       payloadJSON,
		SourceEventID: parseSourceEventID(evt.EventID),
	})
	if err != nil {
		if errors.Is(err, store.ErrDuplicateNotification) {
			c.log.InfoContext(ctx, "achievement_unlocked notification already exists, skipping", "event_id", evt.EventID)
			return nil
		}
		return fmt.Errorf("create achievement_unlocked notification: %w", err)
	}

	c.pub.PublishToPlayer(ctx, playerID, sharedws.Event{
		Type:    sharedws.EventNotificationReceived,
		Payload: n,
	})

	c.log.DebugContext(ctx, "sent achievement_unlocked notification",
		"event_id", evt.EventID,
		"player_id", playerID,
		"achievement_key", evt.AchievementKey,
		"tier", evt.Tier,
	)
	return nil
}

// parseSourceEventID turns a string event_id into a pointer for CreateParams.
// Returns nil on empty or invalid input so the NULL constraint on
// source_event_id applies.
func parseSourceEventID(eventID string) *uuid.UUID {
	if eventID == "" {
		return nil
	}
	id, err := uuid.Parse(eventID)
	if err != nil {
		return nil
	}
	return &id
}

// asynqSlogAdapter bridges Asynq's Logger interface to slog.
type asynqSlogAdapter struct{ log *slog.Logger }

func (a asynqSlogAdapter) Debug(args ...any) { a.log.Debug(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Info(args ...any)  { a.log.Info(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Warn(args ...any)  { a.log.Warn(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Error(args ...any) { a.log.Error(fmt.Sprint(args...)) }
func (a asynqSlogAdapter) Fatal(args ...any) { a.log.Error(fmt.Sprint(args...)) }

// registerQueueCollector exposes the notification queue depth on /metrics
// while Run is active.
func registerQueueCollector(log *slog.Logger, c prometheus.Collector) {
	if err := prometheus.Register(c); err != nil {
		var are prometheus.AlreadyRegisteredError
		if !errors.As(err, &are) {
			log.Warn("register asynq queue collector", "error", err)
		}
	}
}
