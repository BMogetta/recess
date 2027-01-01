package consumer

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	sharedevents "github.com/recess/shared/events"
)

func TestSessionFinished_WithoutSessionIDIsSkipped(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		Players: []sharedevents.SessionPlayer{{PlayerID: uuid.NewString()}},
	})

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v, want nil (skipped, not retried)", err)
	}
	if clr.sessionID != "" || len(clr.players) != 0 {
		t.Errorf("ClearSession called for an event without session_id")
	}
}

func TestSessionFinished_SkipsInvalidPlayerIDs(t *testing.T) {
	clr := &recordingClearer{}
	c := &SessionFinishedConsumer{clearer: clr, log: slog.Default()}
	session, p1 := uuid.NewString(), uuid.New()
	payload, _ := json.Marshal(sharedevents.GameSessionFinished{
		SessionID: session,
		Players:   []sharedevents.SessionPlayer{{PlayerID: "not-a-uuid"}, {PlayerID: p1.String()}},
	})

	if err := c.handle(context.Background(), payload); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if clr.sessionID != session || len(clr.players) != 1 || clr.players[0] != p1 {
		t.Errorf("ClearSession(%s, %v), want (%s, [%s])", clr.sessionID, clr.players, session, p1)
	}
}
