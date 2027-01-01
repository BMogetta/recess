package grpchandler

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/recess/game-server/internal/domain/runtime"
	gamev1 "github.com/recess/shared/proto/game/v1"
)

// A ranked StartSession for a waiting room creates the session and returns
// its id.
func TestStartSession_StartsRankedSession(t *testing.T) {
	h, st, _, roomID := newRankedRoom(t)
	h.rt = runtime.New(st, nil, nil, nil, nil)

	resp, err := h.StartSession(context.Background(), &gamev1.StartSessionRequest{RoomId: roomID.String(), Mode: "ranked"})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	id, err := uuid.Parse(resp.SessionId)
	if err != nil {
		t.Fatalf("session id %q: %v", resp.SessionId, err)
	}
	if _, ok := st.Sessions[id]; !ok {
		t.Fatalf("session %s not stored", id)
	}
}
