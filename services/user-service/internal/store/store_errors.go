package store

import "errors"

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	// ErrForbidden means the actor's role does not allow the operation on
	// the target (for example a manager banning another manager).
	ErrForbidden = errors.New("forbidden")

	// Friend request outcomes that create nothing.
	ErrAlreadyFriends       = errors.New("already friends")
	ErrFriendRequestPending = errors.New("friend request already pending")
	ErrFriendshipBlocked    = errors.New("friendship blocked")
)
