package store

import "errors"

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	// ErrForbidden means the actor's role does not allow the operation on
	// the target (for example a manager banning another manager).
	ErrForbidden = errors.New("forbidden")
)
