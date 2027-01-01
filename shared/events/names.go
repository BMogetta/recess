package events

import "time"

// Names shared by the producer and the consumers of each async message. Both
// sides use these constants, so a rename on one side cannot silence the
// other: it changes both or fails to compile. TestNamesAreNotSpelledAsLiterals
// fails when a service spells one of the values as a literal again.

// Redis Streams: one stream per event, one consumer group per consuming
// service.
const (
	// StreamGameSessionFinished carries GameSessionFinished: game-server
	// produces it; rating-service, user-service and match-service consume it.
	StreamGameSessionFinished = "game.session.finished"
	// StreamPlayerBanned carries PlayerBanned: user-service produces it;
	// auth-service, match-service and notification-service consume it.
	StreamPlayerBanned = "player.banned"
)

// Redis Pub/Sub channels, where every replica of the consumer must see each
// message.
const (
	// ChannelPlayerSessionRevoked carries PlayerSessionRevoked: user-service
	// and auth-service publish it; ws-gateway closes the player's sockets.
	ChannelPlayerSessionRevoked = "player.session.revoked"
	// ChannelAdminBroadcastSent carries AdminBroadcastSent: user-service
	// publishes it; every ws-gateway replica sends it to its clients.
	ChannelAdminBroadcastSent = "admin.broadcast.sent"
	// ChannelPlayerUnbanned carries PlayerUnbanned: user-service publishes
	// it; no consumer is wired today.
	ChannelPlayerUnbanned = "player.unbanned"
)

// Asynq queues a service serves for its own tasks (timers, expiries). The
// producer and the server are the same service, but both sides still use the
// constant so the queue, its metrics and its archive never drift apart.
const (
	// QueueGame is the Asynq queue game-server serves (turn and ready timers).
	QueueGame = "game"
	// QueueMatch is the Asynq queue match-service serves (match expiry).
	QueueMatch = "match"
)

// Asynq tasks from user-service to notification-service.
const (
	// QueueNotification is the Asynq queue notification-service serves.
	QueueNotification = "notification"
	// TaskFriendshipRequested carries FriendshipRequested.
	TaskFriendshipRequested = "notification:friendship-requested"
	// TaskFriendshipAccepted carries FriendshipAccepted.
	TaskFriendshipAccepted = "notification:friendship-accepted"
	// TaskAchievementUnlocked carries AchievementUnlocked.
	TaskAchievementUnlocked = "notification:achievement-unlocked"
)

// Bot activation: match-service enqueues one task per activation on the
// bot's own queue, which only that bot's bot-runner server serves (an Asynq
// server consumes every task in the queues it serves).
const (
	// QueueBotActivatePrefix prefixes each bot's activation queue.
	QueueBotActivatePrefix = "bot-activate:"
	// TaskBotActivatePrefix prefixes each bot's activation task type.
	TaskBotActivatePrefix = "bot:activate:"
)

// BotActivateQueue is the Asynq queue that carries botID's activations.
func BotActivateQueue(botID string) string { return QueueBotActivatePrefix + botID }

// BotActivateTaskType is the Asynq task type of botID's activations.
func BotActivateTaskType(botID string) string { return TaskBotActivatePrefix + botID }

// BotActivate is the payload of a bot activation task. HumanID and IssuedAt
// are empty on tasks enqueued before match-service started sending them.
type BotActivate struct {
	PlayerID string    `json:"player_id"`
	HumanID  string    `json:"human_id"`
	IssuedAt time.Time `json:"issued_at"`
}
