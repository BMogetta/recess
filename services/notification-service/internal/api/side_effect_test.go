package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/notification-service/internal/store"
)

// friendCall is one executor call: which method, and for which pair.
type friendCall struct {
	method                   string
	requesterID, addresseeID uuid.UUID
}

// recordingExecutor records every call and fails them all with err.
type recordingExecutor struct {
	calls []friendCall
	err   error
}

func (e *recordingExecutor) AcceptFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) error {
	e.calls = append(e.calls, friendCall{"accept", requesterID, addresseeID})
	return e.err
}

func (e *recordingExecutor) DeclineFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) error {
	e.calls = append(e.calls, friendCall{"decline", requesterID, addresseeID})
	return e.err
}

// seedFriendRequest stores an open friend_request notification for addressee
// with the given payload and returns its id.
func seedFriendRequest(st *mockStore, addressee uuid.UUID, payload string) uuid.UUID {
	id := uuid.New()
	expires := time.Now().Add(24 * time.Hour)
	st.notifications[id] = store.Notification{
		ID:              id,
		PlayerID:        addressee,
		Type:            store.NotificationTypeFriendRequest,
		Payload:         json.RawMessage(payload),
		ActionExpiresAt: &expires,
		CreatedAt:       time.Now(),
	}
	return id
}

func fromPayload(requester uuid.UUID) string {
	return `{"from_player_id":"` + requester.String() + `"}`
}

func newExecutorHandler(st NotificationStore, ex ActionExecutor) http.Handler {
	r := chi.NewRouter()
	New(st, &stubPublisher{}, ex, slog.Default()).RegisterRoutes(r)
	return r
}

// Each action on a friend request reaches user-service with the requester
// from the payload and the notification's owner as addressee.
func TestFriendRequestActionCallsUserService(t *testing.T) {
	for _, action := range []string{"accept", "decline"} {
		t.Run(action, func(t *testing.T) {
			st := newMockStore()
			ex := &recordingExecutor{}
			addressee, requester := uuid.New(), uuid.New()
			id := seedFriendRequest(st, addressee, fromPayload(requester))

			rec := postAs(t, newExecutorHandler(st, ex), "/api/v1/notifications/"+id.String()+"/"+action, addressee, nil)

			if rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
			want := friendCall{action, requester, addressee}
			if len(ex.calls) != 1 || ex.calls[0] != want {
				t.Errorf("calls = %+v, want [%+v]", ex.calls, want)
			}
		})
	}
}

// A second decline is refused before user-service is called again.
func TestDeclineFriendRequestRunsOnce(t *testing.T) {
	st := newMockStore()
	ex := &recordingExecutor{}
	addressee := uuid.New()
	id := seedFriendRequest(st, addressee, fromPayload(uuid.New()))
	h := newExecutorHandler(st, ex)

	_ = postAs(t, h, "/api/v1/notifications/"+id.String()+"/decline", addressee, nil)
	rec := postAs(t, h, "/api/v1/notifications/"+id.String()+"/decline", addressee, nil)

	if rec.Code != http.StatusConflict {
		t.Errorf("expected 409 on the second decline, got %d", rec.Code)
	}
	if len(ex.calls) != 1 {
		t.Errorf("user-service called %d times, want 1", len(ex.calls))
	}
}

// A failed side effect is logged; the recorded action still answers 204.
func TestDeclineFriendRequestSideEffectFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		payload   string
		err       error
		wantCalls int
	}{
		"user-service error": {fromPayload(uuid.New()), errors.New("unavailable"), 1},
		"bad payload":        {`not json`, nil, 0},
		"bad requester id":   {`{"from_player_id":"nope"}`, nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			st := newMockStore()
			ex := &recordingExecutor{err: tc.err}
			addressee := uuid.New()
			id := seedFriendRequest(st, addressee, tc.payload)

			rec := postAs(t, newExecutorHandler(st, ex), "/api/v1/notifications/"+id.String()+"/decline", addressee, nil)

			if rec.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
			}
			if st.actions[id] != "declined" {
				t.Errorf("action = %q, want declined", st.actions[id])
			}
			if len(ex.calls) != tc.wantCalls {
				t.Errorf("user-service called %d times, want %d", len(ex.calls), tc.wantCalls)
			}
		})
	}
}

// Declining a notification that is not a friend request calls nothing.
func TestDeclineRoomInvitationCallsNothing(t *testing.T) {
	st := newMockStore()
	ex := &recordingExecutor{}
	player := uuid.New()
	id := uuid.New()
	st.notifications[id] = store.Notification{
		ID:        id,
		PlayerID:  player,
		Type:      store.NotificationTypeRoomInvitation,
		Payload:   json.RawMessage(`{}`),
		CreatedAt: time.Now(),
	}

	rec := postAs(t, newExecutorHandler(st, ex), "/api/v1/notifications/"+id.String()+"/decline", player, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if len(ex.calls) != 0 {
		t.Errorf("unexpected calls %+v", ex.calls)
	}
}
