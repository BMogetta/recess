package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/avatar"
	sharedmw "github.com/recess/shared/middleware"
)

// fakeAvatarSource answers with the generated default, or fails when err
// is set, and records each call.
type fakeAvatarSource struct {
	calls [][]string
	err   error
}

func (f *fakeAvatarSource) Avatars(_ context.Context, ids []string) (map[string]avatar.Spec, error) {
	f.calls = append(f.calls, append([]string(nil), ids...))
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]avatar.Spec, len(ids))
	for _, id := range ids {
		out[id] = avatar.Default(id)
	}
	return out, nil
}

func newAvatarRouter(st store.Store, src AvatarSource) http.Handler {
	pub := &Publisher{rdb: nil}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, pub, noopAuth, nil, "chat-service-test", newMockUserChecker(), nil, nil, src, nil)
}

func seedRoomChat(st *mockStore, reader uuid.UUID, authors ...uuid.UUID) uuid.UUID {
	roomID := uuid.New()
	st.participants[st.participantKey(roomID, reader)] = true
	for _, a := range authors {
		st.roomMessages[roomID] = append(st.roomMessages[roomID], store.RoomMessage{
			ID: uuid.New(), RoomID: roomID, PlayerID: a, Content: "hi", CreatedAt: time.Now(),
		})
	}
	return roomID
}

type roomMessagesBody struct {
	Items []struct {
		PlayerID string       `json:"player_id"`
		Avatar   *avatar.Spec `json:"avatar"`
	} `json:"items"`
}

func TestGetRoomMessages_CarryAuthorAvatars(t *testing.T) {
	st := newMockStore()
	reader, other := uuid.New(), uuid.New()
	roomID := seedRoomChat(st, reader, reader, other, reader)
	src := &fakeAvatarSource{}

	rec := getJSONAs(t, newAvatarRouter(st, src), "/api/v1/rooms/"+roomID.String()+"/messages", reader, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeResponse[roomMessagesBody](t, rec)
	if len(body.Items) != 3 {
		t.Fatalf("got %d messages, want 3", len(body.Items))
	}
	for _, m := range body.Items {
		if m.Avatar == nil || !avatar.Equal(*m.Avatar, avatar.Default(m.PlayerID)) {
			t.Errorf("message by %s: missing or wrong avatar", m.PlayerID)
		}
	}
	if len(src.calls) != 1 {
		t.Fatalf("got %d avatar calls, want 1 for the whole page", len(src.calls))
	}
}

func TestGetRoomMessages_ServedWithoutAvatarsWhenUserServiceFails(t *testing.T) {
	st := newMockStore()
	reader := uuid.New()
	roomID := seedRoomChat(st, reader, reader)

	rec := getJSONAs(t, newAvatarRouter(st, &fakeAvatarSource{err: errors.New("unavailable")}),
		"/api/v1/rooms/"+roomID.String()+"/messages", reader, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeResponse[roomMessagesBody](t, rec)
	if len(body.Items) != 1 || body.Items[0].Avatar != nil {
		t.Fatalf("want the message without an avatar, got %+v", body.Items)
	}
}

func TestGetRoomMessages_NoAvatarCallForEmptyRoom(t *testing.T) {
	st := newMockStore()
	reader := uuid.New()
	roomID := seedRoomChat(st, reader)
	src := &fakeAvatarSource{}

	rec := getJSONAs(t, newAvatarRouter(st, src), "/api/v1/rooms/"+roomID.String()+"/messages", reader, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if len(src.calls) != 0 {
		t.Fatalf("an empty page must not call user-service, got %v", src.calls)
	}
}

type conversationsBody []struct {
	OtherPlayerID string       `json:"other_player_id"`
	OtherAvatar   *avatar.Spec `json:"other_avatar"`
}

func TestListDMConversations_CarryOtherAvatars(t *testing.T) {
	st := newMockStore()
	me := uuid.New()
	a, b := uuid.New(), uuid.New()
	st.conversations = []store.DMConversation{
		{OtherPlayerID: a, OtherUsername: "a", LastMessage: "x", LastMessageAt: time.Now()},
		{OtherPlayerID: b, OtherUsername: "b", LastMessage: "y", LastMessageAt: time.Now()},
	}
	src := &fakeAvatarSource{}

	rec := getJSONAs(t, newAvatarRouter(st, src), "/api/v1/players/"+me.String()+"/dm/conversations", me, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeResponse[conversationsBody](t, rec)
	if len(body) != 2 {
		t.Fatalf("got %d conversations, want 2", len(body))
	}
	for _, c := range body {
		if c.OtherAvatar == nil || !avatar.Equal(*c.OtherAvatar, avatar.Default(c.OtherPlayerID)) {
			t.Errorf("conversation with %s: missing or wrong avatar", c.OtherPlayerID)
		}
	}
	if len(src.calls) != 1 || len(src.calls[0]) != 2 {
		t.Fatalf("avatar calls = %v, want one call with both players", src.calls)
	}
}

func TestListDMConversations_ServedWithoutAvatarsWhenUserServiceFails(t *testing.T) {
	st := newMockStore()
	me, a := uuid.New(), uuid.New()
	st.conversations = []store.DMConversation{{OtherPlayerID: a, OtherUsername: "a", LastMessageAt: time.Now()}}

	rec := getJSONAs(t, newAvatarRouter(st, &fakeAvatarSource{err: errors.New("unavailable")}),
		"/api/v1/players/"+me.String()+"/dm/conversations", me, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeResponse[conversationsBody](t, rec)
	if len(body) != 1 || body[0].OtherAvatar != nil {
		t.Fatalf("want the conversation without an avatar, got %+v", body)
	}
}
