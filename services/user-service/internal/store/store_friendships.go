package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetFriendship returns the relationship between two players. Rows can exist
// in both directions (for example B blocks A after accepting A's request), so
// a block always wins (callers gate DMs and room joins on it), then an
// accepted friendship beats a stray pending row in the other direction.
func (s *pgStore) GetFriendship(ctx context.Context, playerA, playerB uuid.UUID) (Friendship, error) {
	row := s.db.QueryRow(ctx, `
		SELECT requester_id, addressee_id, status, note, created_at, updated_at
		FROM users.friendships
		WHERE (requester_id = $1 AND addressee_id = $2)
		   OR (requester_id = $2 AND addressee_id = $1)
		ORDER BY CASE status WHEN 'blocked' THEN 0 WHEN 'accepted' THEN 1 ELSE 2 END, updated_at DESC
		LIMIT 1
	`, playerA, playerB)

	var f Friendship
	err := row.Scan(&f.RequesterID, &f.AddresseeID, &f.Status, &f.Note, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// No relationship — return zero value with empty status.
		return Friendship{}, nil
	}
	return f, err
}

func (s *pgStore) ListFriends(ctx context.Context, playerID uuid.UUID) ([]FriendshipView, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END AS friend_id,
			p.username AS friend_username,
			p.avatar_url AS friend_avatar_url,
			pp.avatar AS friend_avatar,
			f.status,
			f.created_at
		FROM users.friendships f
		JOIN public.players p ON p.id = CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END
		LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
		WHERE (f.requester_id = $1 OR f.addressee_id = $1) AND f.status = 'accepted'
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFriendshipViews(ctx, rows)
}

func (s *pgStore) ListPendingFriendRequests(ctx context.Context, playerID uuid.UUID) ([]FriendshipView, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			f.requester_id AS friend_id,
			p.username AS friend_username,
			p.avatar_url AS friend_avatar_url,
			pp.avatar AS friend_avatar,
			f.status,
			f.created_at
		FROM users.friendships f
		JOIN public.players p ON p.id = f.requester_id
		LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
		WHERE f.addressee_id = $1 AND f.status = 'pending'
		ORDER BY f.created_at DESC
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFriendshipViews(ctx, rows)
}

// SendFriendRequest creates a pending request from requester to addressee,
// looking at rows in both directions first:
//   - a block either way returns ErrFriendshipBlocked;
//   - an accepted friendship either way returns ErrAlreadyFriends;
//   - a pending request from requester returns ErrFriendRequestPending;
//   - a pending request from addressee is accepted instead (both players
//     asked, so they are friends) and the accepted row is returned, with the
//     addressee as its requester.
//
// The pair is serialized with an advisory lock, so two players asking each
// other at the same time end up friends instead of with two pending rows.
func (s *pgStore) SendFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (Friendship, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Friendship{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockFriendshipPair(ctx, tx, requesterID, addresseeID); err != nil {
		return Friendship{}, err
	}

	rows, err := tx.Query(ctx, `
		SELECT requester_id, addressee_id, status, note, created_at, updated_at
		FROM users.friendships
		WHERE (requester_id = $1 AND addressee_id = $2)
		   OR (requester_id = $2 AND addressee_id = $1)
	`, requesterID, addresseeID)
	if err != nil {
		return Friendship{}, err
	}
	existing, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Friendship, error) {
		var f Friendship
		err := row.Scan(&f.RequesterID, &f.AddresseeID, &f.Status, &f.Note, &f.CreatedAt, &f.UpdatedAt)
		return f, err
	})
	if err != nil {
		return Friendship{}, err
	}

	reversePending := false
	for _, f := range existing {
		switch {
		case f.Status == FriendshipStatusBlocked:
			return Friendship{}, ErrFriendshipBlocked
		case f.Status == FriendshipStatusAccepted:
			return Friendship{}, ErrAlreadyFriends
		case f.Status == FriendshipStatusPending && f.RequesterID == requesterID:
			return Friendship{}, ErrFriendRequestPending
		case f.Status == FriendshipStatusPending:
			reversePending = true
		}
	}

	var row pgx.Row
	if reversePending {
		row = tx.QueryRow(ctx, `
			UPDATE users.friendships
			SET status = 'accepted', updated_at = NOW()
			WHERE requester_id = $1 AND addressee_id = $2 AND status = 'pending'
			RETURNING requester_id, addressee_id, status, note, created_at, updated_at
		`, addresseeID, requesterID)
	} else {
		row = tx.QueryRow(ctx, `
			INSERT INTO users.friendships (requester_id, addressee_id, status)
			VALUES ($1, $2, 'pending')
			RETURNING requester_id, addressee_id, status, note, created_at, updated_at
		`, requesterID, addresseeID)
	}
	var f Friendship
	if err := row.Scan(&f.RequesterID, &f.AddresseeID, &f.Status, &f.Note, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return Friendship{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Friendship{}, err
	}
	return f, nil
}

func (s *pgStore) AcceptFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (Friendship, error) {
	row := s.db.QueryRow(ctx, `
		UPDATE users.friendships
		SET status = 'accepted', updated_at = NOW()
		WHERE requester_id = $1 AND addressee_id = $2 AND status = 'pending'
		RETURNING requester_id, addressee_id, status, note, created_at, updated_at
	`, requesterID, addresseeID)

	var f Friendship
	err := row.Scan(&f.RequesterID, &f.AddresseeID, &f.Status, &f.Note, &f.CreatedAt, &f.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Friendship{}, ErrNotFound
	}
	return f, err
}

func (s *pgStore) DeclineFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM users.friendships
		WHERE requester_id = $1 AND addressee_id = $2 AND status = 'pending'
	`, requesterID, addresseeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// BlockPlayer records requester's block on addressee and, in the same
// transaction, deletes any pending or accepted row in the other direction, so
// after a block no row in either direction says the players are friends or
// have a request open. A block placed by addressee stays: each player's block
// is lifted only by that player. Unblocking later leaves no relationship, so a
// new friend request starts from scratch.
func (s *pgStore) BlockPlayer(ctx context.Context, requesterID, addresseeID uuid.UUID) (Friendship, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Friendship{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockFriendshipPair(ctx, tx, requesterID, addresseeID); err != nil {
		return Friendship{}, err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM users.friendships
		WHERE requester_id = $2 AND addressee_id = $1 AND status <> 'blocked'
	`, requesterID, addresseeID); err != nil {
		return Friendship{}, err
	}
	// The requester's own row, whatever its status, becomes the block.
	row := tx.QueryRow(ctx, `
		INSERT INTO users.friendships (requester_id, addressee_id, status)
		VALUES ($1, $2, 'blocked')
		ON CONFLICT (requester_id, addressee_id)
		DO UPDATE SET status = 'blocked', note = NULL, updated_at = NOW()
		RETURNING requester_id, addressee_id, status, note, created_at, updated_at
	`, requesterID, addresseeID)

	var f Friendship
	if err := row.Scan(&f.RequesterID, &f.AddresseeID, &f.Status, &f.Note, &f.CreatedAt, &f.UpdatedAt); err != nil {
		return Friendship{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Friendship{}, err
	}
	return f, nil
}

func (s *pgStore) UnblockPlayer(ctx context.Context, requesterID, addresseeID uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM users.friendships
		WHERE requester_id = $1 AND addressee_id = $2 AND status = 'blocked'
	`, requesterID, addresseeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *pgStore) ListBlockedPlayers(ctx context.Context, playerID uuid.UUID) ([]BlockedPlayer, error) {
	rows, err := s.db.Query(ctx, `
		SELECT f.addressee_id, p.username, pp.avatar, f.updated_at
		FROM users.friendships f
		JOIN public.players p ON p.id = f.addressee_id
		LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
		WHERE f.requester_id = $1 AND f.status = 'blocked'
		ORDER BY f.updated_at DESC
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BlockedPlayer{}
	for rows.Next() {
		var b BlockedPlayer
		var spec []byte
		if err := rows.Scan(&b.PlayerID, &b.Username, &spec, &b.BlockedAt); err != nil {
			return nil, err
		}
		b.Avatar = storedOrDefaultAvatar(ctx, b.PlayerID, spec)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *pgStore) RemoveFriend(ctx context.Context, playerA, playerB uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM users.friendships
		WHERE ((requester_id = $1 AND addressee_id = $2)
		    OR (requester_id = $2 AND addressee_id = $1))
		  AND status = 'accepted'
	`, playerA, playerB)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- helpers -----------------------------------------------------------------

// lockFriendshipPair serializes writes that read and change both directions of
// a pair, so concurrent requests and blocks between the same two players see
// each other's rows. The lock is released when tx ends.
func lockFriendshipPair(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) error {
	lo, hi := a.String(), b.String()
	if hi < lo {
		lo, hi = hi, lo
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "friendship:"+lo+":"+hi)
	return err
}

func scanFriendshipViews(ctx context.Context, rows pgx.Rows) ([]FriendshipView, error) {
	var out []FriendshipView
	for rows.Next() {
		var fv FriendshipView
		var spec []byte
		if err := rows.Scan(&fv.FriendID, &fv.FriendUsername, &fv.FriendAvatarURL, &spec, &fv.Status, &fv.CreatedAt); err != nil {
			return nil, err
		}
		fv.FriendAvatar = storedOrDefaultAvatar(ctx, fv.FriendID, spec)
		out = append(out, fv)
	}
	return out, rows.Err()
}

// ListActivityFriends returns the accepted friends of playerID who show their
// online status and share no block with playerID, and the players in a block
// with playerID in either direction. A friend who hides their online status
// hides what they are playing too.
func (s *pgStore) ListActivityFriends(ctx context.Context, playerID uuid.UUID) (friends, blocked []uuid.UUID, err error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END AS other_id,
			f.status
		FROM users.friendships f
		WHERE (f.requester_id = $1 OR f.addressee_id = $1)
		  AND f.status IN ('accepted', 'blocked')
	`, playerID)
	if err != nil {
		return nil, nil, fmt.Errorf("ListActivityFriends: %w", err)
	}
	defer rows.Close()

	accepted := []uuid.UUID{}
	blockedSet := map[uuid.UUID]struct{}{}
	for rows.Next() {
		var id uuid.UUID
		var status FriendshipStatus
		if err := rows.Scan(&id, &status); err != nil {
			return nil, nil, fmt.Errorf("ListActivityFriends scan: %w", err)
		}
		if status == FriendshipStatusBlocked {
			blockedSet[id] = struct{}{}
		} else {
			accepted = append(accepted, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("ListActivityFriends rows: %w", err)
	}

	visible, err := s.GetPresenceVisibility(ctx, accepted)
	if err != nil {
		return nil, nil, fmt.Errorf("ListActivityFriends: %w", err)
	}
	friends = []uuid.UUID{}
	for _, id := range accepted {
		if _, isBlocked := blockedSet[id]; isBlocked || !visible[id] {
			continue
		}
		friends = append(friends, id)
	}
	blocked = make([]uuid.UUID, 0, len(blockedSet))
	for id := range blockedSet {
		blocked = append(blocked, id)
	}
	return friends, blocked, nil
}
