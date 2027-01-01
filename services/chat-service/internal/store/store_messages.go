package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/recess/shared/taskoutbox"
)

// --- Room chat ---------------------------------------------------------------

func (s *pgStore) SaveRoomMessage(ctx context.Context, roomID, playerID uuid.UUID, content string, gif *MessageGif) (RoomMessage, error) {
	row := s.db.QueryRow(ctx,
		`INSERT INTO room_messages (room_id, player_id, content, gif)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, room_id, player_id, content, gif, reported, hidden, created_at`,
		roomID, playerID, content, gif,
	)
	var m RoomMessage
	if err := row.Scan(&m.ID, &m.RoomID, &m.PlayerID, &m.Content, &m.Gif, &m.Reported, &m.Hidden, &m.CreatedAt); err != nil {
		return RoomMessage{}, fmt.Errorf("SaveRoomMessage: %w", err)
	}
	return m, nil
}

// GetRoomMessages returns the newest limit messages of the room older than
// the before cursor (a message ID of the room; nil for the newest page),
// oldest first, and whether older messages remain. Ties on created_at break
// by id so pages never overlap or skip a row. A cursor that is not a message
// of the room is ErrNotFound.
func (s *pgStore) GetRoomMessages(ctx context.Context, roomID uuid.UUID, before *uuid.UUID, limit int) ([]RoomMessage, bool, error) {
	// Two fixed statements rather than one with an optional cursor: a cached
	// generic plan could not turn "$n IS NULL OR ..." into an index bound.
	var rows pgx.Rows
	var err error
	if before == nil {
		rows, err = s.db.Query(ctx,
			`SELECT id, room_id, player_id, content, gif, reported, hidden, created_at
			 FROM room_messages
			 WHERE room_id = $1
			 ORDER BY created_at DESC, id DESC
			 LIMIT $2`,
			roomID, limit+1, // one row past the page tells whether older ones remain
		)
	} else {
		var at time.Time
		err = s.db.QueryRow(ctx,
			`SELECT created_at FROM room_messages WHERE id = $1 AND room_id = $2`,
			*before, roomID,
		).Scan(&at)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, ErrNotFound
		}
		if err != nil {
			return nil, false, fmt.Errorf("GetRoomMessages cursor: %w", err)
		}
		rows, err = s.db.Query(ctx,
			`SELECT id, room_id, player_id, content, gif, reported, hidden, created_at
			 FROM room_messages
			 WHERE room_id = $1 AND (created_at, id) < ($2, $3)
			 ORDER BY created_at DESC, id DESC
			 LIMIT $4`,
			roomID, at, *before, limit+1,
		)
	}
	if err != nil {
		return nil, false, fmt.Errorf("GetRoomMessages: %w", err)
	}
	defer rows.Close()

	messages := []RoomMessage{}
	for rows.Next() {
		var m RoomMessage
		if err := rows.Scan(&m.ID, &m.RoomID, &m.PlayerID, &m.Content, &m.Gif, &m.Reported, &m.Hidden, &m.CreatedAt); err != nil {
			return nil, false, fmt.Errorf("GetRoomMessages scan: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("GetRoomMessages: %w", err)
	}
	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}
	slices.Reverse(messages)
	return messages, hasMore, nil
}

func (s *pgStore) CountRoomMessages(ctx context.Context, roomID uuid.UUID) (int, error) {
	var count int
	err := s.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM room_messages WHERE room_id = $1`,
		roomID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountRoomMessages: %w", err)
	}
	return count, nil
}

// HideRoomMessage hides a message of the given room. Scoping to the room
// keeps the chat_message_hidden event, which is published to that room, in
// step with the row that was actually hidden. The audit task commits with
// the hide, so a hidden message always has its audit row on the way.
func (s *pgStore) HideRoomMessage(ctx context.Context, roomID, messageID uuid.UUID, audit taskoutbox.Task) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("HideRoomMessage begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`UPDATE room_messages SET hidden = true WHERE id = $1 AND room_id = $2`,
		messageID, roomID,
	)
	if err != nil {
		return fmt.Errorf("HideRoomMessage: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := taskoutbox.Insert(ctx, tx, TaskProducer, audit); err != nil {
		return fmt.Errorf("HideRoomMessage: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("HideRoomMessage commit: %w", err)
	}
	return nil
}

// ReportRoomMessage flags a message of roomID. A message of another room is
// ErrNotFound, so a participant of one room can only report its own messages.
func (s *pgStore) ReportRoomMessage(ctx context.Context, roomID, messageID uuid.UUID) error {
	tag, err := s.db.Exec(ctx,
		`UPDATE room_messages SET reported = true WHERE id = $1 AND room_id = $2`,
		messageID, roomID,
	)
	if err != nil {
		return fmt.Errorf("ReportRoomMessage: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// IsRoomParticipant checks if playerID is seated in roomID.
// Reads from public.room_players — owned by game-server during migration phase.
func (s *pgStore) IsRoomParticipant(ctx context.Context, roomID, playerID uuid.UUID) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM room_players
			WHERE room_id = $1 AND player_id = $2
		)`,
		roomID, playerID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("IsRoomParticipant: %w", err)
	}
	return exists, nil
}

// --- Direct messages ---------------------------------------------------------

func (s *pgStore) SaveDM(ctx context.Context, senderID, receiverID uuid.UUID, content string, gif *MessageGif) (DirectMessage, error) {
	row := s.db.QueryRow(ctx,
		`INSERT INTO direct_messages (sender_id, receiver_id, content, gif)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, sender_id, receiver_id, content, gif, read_at, reported, hidden, created_at`,
		senderID, receiverID, content, gif,
	)
	var m DirectMessage
	if err := row.Scan(&m.ID, &m.SenderID, &m.ReceiverID, &m.Content, &m.Gif, &m.ReadAt, &m.Reported, &m.Hidden, &m.CreatedAt); err != nil {
		return DirectMessage{}, fmt.Errorf("SaveDM: %w", err)
	}
	return m, nil
}

// GetDMHistory returns the newest limit messages between the two players
// older than the before cursor (a message ID of this conversation; nil for
// the newest page), oldest first. A cursor outside the conversation is
// ErrNotFound.
func (s *pgStore) GetDMHistory(ctx context.Context, playerA, playerB uuid.UUID, before *uuid.UUID, limit int) ([]DirectMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	if before == nil {
		rows, err = s.db.Query(ctx,
			`SELECT id, sender_id, receiver_id, content, gif, read_at, reported, hidden, created_at
			 FROM direct_messages
			 WHERE (sender_id = $1 AND receiver_id = $2)
			    OR (sender_id = $2 AND receiver_id = $1)
			 ORDER BY created_at DESC, id DESC
			 LIMIT $3`,
			playerA, playerB, limit,
		)
	} else {
		var at time.Time
		err = s.db.QueryRow(ctx,
			`SELECT created_at FROM direct_messages
			 WHERE id = $1
			   AND ((sender_id = $2 AND receiver_id = $3) OR (sender_id = $3 AND receiver_id = $2))`,
			*before, playerA, playerB,
		).Scan(&at)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("GetDMHistory cursor: %w", err)
		}
		rows, err = s.db.Query(ctx,
			`SELECT id, sender_id, receiver_id, content, gif, read_at, reported, hidden, created_at
			 FROM direct_messages
			 WHERE ((sender_id = $1 AND receiver_id = $2)
			     OR (sender_id = $2 AND receiver_id = $1))
			   AND (created_at, id) < ($3, $4)
			 ORDER BY created_at DESC, id DESC
			 LIMIT $5`,
			playerA, playerB, at, *before, limit,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("GetDMHistory: %w", err)
	}
	defer rows.Close()

	messages := []DirectMessage{}
	for rows.Next() {
		var m DirectMessage
		if err := rows.Scan(&m.ID, &m.SenderID, &m.ReceiverID, &m.Content, &m.Gif, &m.ReadAt, &m.Reported, &m.Hidden, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("GetDMHistory scan: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetDMHistory: %w", err)
	}
	slices.Reverse(messages)
	return messages, nil
}

func (s *pgStore) MarkDMRead(ctx context.Context, messageID, receiverID uuid.UUID) (uuid.UUID, bool, error) {
	// Mark + fetch sender in one round trip. RETURNING fires only when the
	// UPDATE touches a row, so an empty result set means either (a) the
	// message doesn't exist, (b) the caller isn't the receiver, or (c) it
	// was already read — none of which should produce a dm_read broadcast.
	var senderID uuid.UUID
	err := s.db.QueryRow(ctx,
		`UPDATE direct_messages
		 SET read_at = NOW()
		 WHERE id = $1 AND receiver_id = $2 AND read_at IS NULL
		 RETURNING sender_id`,
		messageID, receiverID,
	).Scan(&senderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, fmt.Errorf("MarkDMRead: %w", err)
	}
	return senderID, true, nil
}

// MarkDMConversationRead clears the receiver's unread messages from one
// sender in one statement, so a conversation with more unread messages than
// a history page still ends with none.
func (s *pgStore) MarkDMConversationRead(ctx context.Context, receiverID, senderID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.db.Query(ctx,
		`UPDATE direct_messages
		 SET read_at = NOW()
		 WHERE receiver_id = $1 AND sender_id = $2 AND read_at IS NULL
		 RETURNING id`,
		receiverID, senderID,
	)
	if err != nil {
		return nil, fmt.Errorf("MarkDMConversationRead: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("MarkDMConversationRead: %w", err)
	}
	return ids, nil
}

func (s *pgStore) GetUnreadDMCount(ctx context.Context, playerID uuid.UUID) (int, error) {
	var count int
	err := s.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM direct_messages
		 WHERE receiver_id = $1 AND read_at IS NULL AND hidden = false`,
		playerID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("GetUnreadDMCount: %w", err)
	}
	return count, nil
}

func (s *pgStore) ListDMConversations(ctx context.Context, playerID uuid.UUID) ([]DMConversation, error) {
	rows, err := s.db.Query(ctx, `
		WITH conversations AS (
			SELECT DISTINCT
				CASE WHEN sender_id = $1 THEN receiver_id ELSE sender_id END as other_id
			FROM direct_messages
			WHERE sender_id = $1 OR receiver_id = $1
		),
		latest_msg AS (
			SELECT DISTINCT ON (
				CASE WHEN dm.sender_id = $1 THEN dm.receiver_id ELSE dm.sender_id END
			)
				CASE WHEN dm.sender_id = $1 THEN dm.receiver_id ELSE dm.sender_id END as other_id,
				dm.content as last_message,
				dm.gif IS NOT NULL as last_message_gif,
				dm.created_at as last_message_at
			FROM direct_messages dm
			WHERE dm.sender_id = $1 OR dm.receiver_id = $1
			ORDER BY
				CASE WHEN dm.sender_id = $1 THEN dm.receiver_id ELSE dm.sender_id END,
				dm.created_at DESC
		),
		unread AS (
			SELECT
				sender_id as other_id,
				COUNT(*) as unread_count
			FROM direct_messages
			WHERE receiver_id = $1 AND read_at IS NULL AND hidden = false
			GROUP BY sender_id
		)
		SELECT
			c.other_id,
			p.username,
			p.avatar_url,
			COALESCE(lm.last_message, ''),
			COALESCE(lm.last_message_gif, false),
			COALESCE(lm.last_message_at, NOW()),
			COALESCE(u.unread_count, 0)
		FROM conversations c
		JOIN public.players p ON p.id = c.other_id
		LEFT JOIN latest_msg lm ON lm.other_id = c.other_id
		LEFT JOIN unread u ON u.other_id = c.other_id
		ORDER BY lm.last_message_at DESC NULLS LAST`,
		playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListDMConversations: %w", err)
	}
	defer rows.Close()

	convos := []DMConversation{}
	for rows.Next() {
		var c DMConversation
		if err := rows.Scan(&c.OtherPlayerID, &c.OtherUsername, &c.OtherAvatarURL, &c.LastMessage, &c.LastMessageGif, &c.LastMessageAt, &c.UnreadCount); err != nil {
			return nil, fmt.Errorf("ListDMConversations scan: %w", err)
		}
		convos = append(convos, c)
	}
	return convos, rows.Err()
}

func (s *pgStore) ReportDM(ctx context.Context, messageID, playerA, playerB uuid.UUID) error {
	tag, err := s.db.Exec(ctx,
		`UPDATE direct_messages SET reported = true
		 WHERE id = $1
		   AND ((sender_id = $2 AND receiver_id = $3) OR (sender_id = $3 AND receiver_id = $2))`,
		messageID, playerA, playerB,
	)
	if err != nil {
		return fmt.Errorf("ReportDM: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("ReportDM: message not found")
	}
	return nil
}
