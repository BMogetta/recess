package store

import "errors"

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	// ErrForbidden means the actor's role does not allow the operation on
	// the target (for example a manager banning another manager).
	ErrForbidden = errors.New("forbidden")
	// ErrBanNotOfReportedPlayer means a report review named a ban that does
	// not belong to the reported player.
	ErrBanNotOfReportedPlayer = errors.New("ban does not belong to the reported player")

	// Friend request outcomes that create nothing.
	ErrAlreadyFriends       = errors.New("already friends")
	ErrFriendRequestPending = errors.New("friend request already pending")
	ErrFriendshipBlocked    = errors.New("friendship blocked")

	// ErrTitleNotUnlocked means a profile title named an achievement the
	// player has not unlocked (or one that does not exist).
	ErrTitleNotUnlocked = errors.New("title achievement not unlocked")
)
