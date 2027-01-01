package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/audit"
	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/taskoutbox"
)

// ErrNotFound means the row to change does not exist (or not in that scope).
var ErrNotFound = errors.New("not found")

// --- Models ------------------------------------------------------------------

// MessageGif is the GIF a message carries: GIPHY's id, title and media URLs
// on GIPHY's CDN, never the file (the provider forbids rehosting).
type MessageGif struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	StillURL string `json:"still_url"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// RoomMessage is a single chat message in a room.
// Messages are auditable and never deleted; managers may hide them.
type RoomMessage struct {
	ID       uuid.UUID `json:"message_id"`
	RoomID   uuid.UUID `json:"room_id"`
	PlayerID uuid.UUID `json:"player_id"`
	Content  string    `json:"content"`
	// Gif is set on a GIF message, whose Content is empty.
	Gif       *MessageGif `json:"gif,omitempty"`
	Reported  bool        `json:"reported"`
	Hidden    bool        `json:"hidden"`
	CreatedAt time.Time   `json:"timestamp"`
}

// DirectMessage is a private message between two players.
type DirectMessage struct {
	ID         uuid.UUID `json:"message_id"`
	SenderID   uuid.UUID `json:"sender_id"`
	ReceiverID uuid.UUID `json:"receiver_id"`
	Content    string    `json:"content"`
	// Gif is set on a GIF message, whose Content is empty.
	Gif       *MessageGif `json:"gif,omitempty"`
	ReadAt    *time.Time  `json:"read_at,omitempty"`
	Reported  bool        `json:"reported"`
	Hidden    bool        `json:"hidden"`
	CreatedAt time.Time   `json:"timestamp"`
}

// DMConversation represents a unique DM conversation partner with summary info.
type DMConversation struct {
	OtherPlayerID  uuid.UUID `json:"other_player_id"`
	OtherUsername  string    `json:"other_username"`
	OtherAvatarURL *string   `json:"other_avatar_url,omitempty"`
	LastMessage    string    `json:"last_message"`
	// LastMessageGif marks a last message that is a GIF (LastMessage empty).
	LastMessageGif bool      `json:"last_message_gif"`
	LastMessageAt  time.Time `json:"last_message_at"`
	UnreadCount    int       `json:"unread_count"`
}

// --- Store interface ---------------------------------------------------------

type Store interface {
	// Room chat
	SaveRoomMessage(ctx context.Context, roomID, playerID uuid.UUID, content string, gif *MessageGif) (RoomMessage, error)
	// GetRoomMessages returns the newest page older than before (nil for the
	// newest), oldest first, and whether older messages remain.
	GetRoomMessages(ctx context.Context, roomID uuid.UUID, before *uuid.UUID, limit int) ([]RoomMessage, bool, error)
	CountRoomMessages(ctx context.Context, roomID uuid.UUID) (int, error)
	// HideRoomMessage hides the message and writes the audit:record task in
	// the same transaction.
	HideRoomMessage(ctx context.Context, roomID, messageID uuid.UUID, audit taskoutbox.Task) error
	ReportRoomMessage(ctx context.Context, roomID, messageID uuid.UUID) error

	// Direct messages
	SaveDM(ctx context.Context, senderID, receiverID uuid.UUID, content string, gif *MessageGif) (DirectMessage, error)
	// GetDMHistory returns the newest page of the conversation older than
	// before (nil for the newest), oldest first.
	GetDMHistory(ctx context.Context, playerA, playerB uuid.UUID, before *uuid.UUID, limit int) ([]DirectMessage, error)
	// MarkDMRead marks the DM read iff the caller is the receiver and the
	// message is unread. Returns the sender_id (so the caller can notify the
	// sender their message was read) and a bool indicating whether the row
	// was actually updated. When marked is false, senderID is uuid.Nil.
	MarkDMRead(ctx context.Context, messageID, receiverID uuid.UUID) (senderID uuid.UUID, marked bool, err error)
	// MarkDMConversationRead marks every unread DM from senderID to
	// receiverID read and returns the IDs it changed (empty when none).
	MarkDMConversationRead(ctx context.Context, receiverID, senderID uuid.UUID) ([]uuid.UUID, error)
	GetUnreadDMCount(ctx context.Context, playerID uuid.UUID) (int, error)
	ListDMConversations(ctx context.Context, playerID uuid.UUID) ([]DMConversation, error)
	ReportDM(ctx context.Context, messageID, playerA, playerB uuid.UUID) error

	// Room participants — needed to validate sender is not a spectator.
	// Chat-service reads from public.room_players (owned by game-server/monolith).
	// Acceptable during migration phase — will be replaced by gRPC call
	// when room-service is extracted.
	IsRoomParticipant(ctx context.Context, roomID, playerID uuid.UUID) (bool, error)

	// RecordDMRead writes the audit:record task for an owner reading the
	// conversation (sorted "a:b" player pair). newTask builds the task for
	// the record ID that every page of this access shares (the open window's
	// ID if the owner started reading this conversation less than
	// audit.DMReadWindow ago, a fresh one otherwise) and the page's time on
	// the database clock. Returns the task written.
	RecordDMRead(ctx context.Context, actorID uuid.UUID, conversation string, newTask func(recordID uuid.UUID, at time.Time) (taskoutbox.Task, error)) (taskoutbox.Task, error)
}

// TaskProducer is chat-service's producer name in task_outbox and the service
// name its audit:record tasks carry.
const TaskProducer = "chat-service"

// --- Postgres implementation -------------------------------------------------

type pgStore struct {
	db *pgxpool.Pool
}

// New connects to Postgres and returns a Store; opts tune the pool
// (pgpool.WithDSNFile).
func New(ctx context.Context, connStr string, opts ...pgpool.Option) (*pgStore, error) {
	pool, err := pgpool.New(ctx, connStr, opts...)
	if err != nil {
		return nil, fmt.Errorf("pgpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &pgStore{db: pool}, nil
}

// TaskOutbox returns the relay store for chat-service's task_outbox rows.
func (s *pgStore) TaskOutbox() *taskoutbox.PG {
	return taskoutbox.NewPG(s.db, TaskProducer)
}

// RecordDMRead opens or reuses the (owner, conversation) window and writes
// the task in one transaction. The upsert's row lock serializes concurrent
// pages, on any replica, so one access never gets two record IDs. The window
// and the page time handed to newTask both come from the database clock,
// which every replica shares.
func (s *pgStore) RecordDMRead(ctx context.Context, actorID uuid.UUID, conversation string, newTask func(recordID uuid.UUID, at time.Time) (taskoutbox.Task, error)) (taskoutbox.Task, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return taskoutbox.Task{}, fmt.Errorf("RecordDMRead begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		recordID uuid.UUID
		at       time.Time
	)
	err = tx.QueryRow(ctx,
		`INSERT INTO dm_read_audit_windows AS w (actor_id, conversation, record_id, started_at)
		 VALUES ($1, $2, $3, NOW())
		 ON CONFLICT (actor_id, conversation) DO UPDATE SET
		   record_id  = CASE WHEN w.started_at > NOW() - make_interval(secs => $4) THEN w.record_id  ELSE EXCLUDED.record_id  END,
		   started_at = CASE WHEN w.started_at > NOW() - make_interval(secs => $4) THEN w.started_at ELSE EXCLUDED.started_at END
		 RETURNING record_id, NOW()`,
		actorID, conversation, uuid.New(), audit.DMReadWindow.Seconds(),
	).Scan(&recordID, &at)
	if err != nil {
		return taskoutbox.Task{}, fmt.Errorf("RecordDMRead window: %w", err)
	}
	task, err := newTask(recordID, at)
	if err != nil {
		return taskoutbox.Task{}, fmt.Errorf("RecordDMRead task: %w", err)
	}
	if err := taskoutbox.Insert(ctx, tx, TaskProducer, task); err != nil {
		return taskoutbox.Task{}, fmt.Errorf("RecordDMRead: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return taskoutbox.Task{}, fmt.Errorf("RecordDMRead commit: %w", err)
	}
	return task, nil
}

// Close releases the connection pool.
func (s *pgStore) Close() {
	s.db.Close()
}

// Ping checks that the database answers, for the readiness probe.
func (s *pgStore) Ping(ctx context.Context) error {
	return s.db.Ping(ctx)
}
