package handler

import (
	"context"

	"github.com/google/uuid"
)

// allVisible is a presence.Visibility where every player shows their status.
type allVisible struct{}

func (allVisible) Visible(_ context.Context, ids []uuid.UUID) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// hiddenSet hides the listed players and shows everyone else.
type hiddenSet map[uuid.UUID]bool

func (h hiddenSet) Visible(_ context.Context, ids []uuid.UUID) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = !h[id]
	}
	return out
}

// unknownVisibility is what a failed lookup looks like: nobody is visible.
type unknownVisibility struct{}

func (unknownVisibility) Visible(_ context.Context, ids []uuid.UUID) map[uuid.UUID]bool {
	return make(map[uuid.UUID]bool, len(ids))
}
