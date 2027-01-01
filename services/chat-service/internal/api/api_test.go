package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/events"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/taskoutbox"
	"github.com/redis/go-redis/v9"
)

// --- mock store --------------------------------------------------------------

type mockStore struct {
	roomMessages  map[uuid.UUID][]store.RoomMessage
	directMsgs    []store.DirectMessage
	participants  map[string]bool // key: "roomID:playerID"
	hidden        map[uuid.UUID]bool
	reported      map[uuid.UUID]bool
	readMessages  map[uuid.UUID]bool
	unreadCounts  map[uuid.UUID]int
	saveDMErr     error
	tasks         []taskoutbox.Task // task_outbox rows (audit:record)
	taskErr       error
	dmReadWindows map[string]uuid.UUID // "actor|conversation" → open record ID
	hideErr       error                // HideRoomMessage fails with it
	reportErr     error                // ReportRoomMessage fails with it
	conversations []store.DMConversation
}

func newMockStore() *mockStore {
	return &mockStore{
		roomMessages: make(map[uuid.UUID][]store.RoomMessage),
		participants: make(map[string]bool),
		hidden:       make(map[uuid.UUID]bool),
		reported:     make(map[uuid.UUID]bool),
		readMessages: make(map[uuid.UUID]bool),
		unreadCounts: make(map[uuid.UUID]int),
	}
}

func (m *mockStore) participantKey(roomID, playerID uuid.UUID) string {
	return roomID.String() + ":" + playerID.String()
}

func (m *mockStore) SaveRoomMessage(_ context.Context, roomID, playerID uuid.UUID, content string, gif *store.MessageGif) (store.RoomMessage, error) {
	msg := store.RoomMessage{
		ID:        uuid.New(),
		RoomID:    roomID,
		PlayerID:  playerID,
		Content:   content,
		Gif:       gif,
		CreatedAt: time.Now(),
	}
	m.roomMessages[roomID] = append(m.roomMessages[roomID], msg)
	return msg, nil
}

// GetRoomMessages pages like the real store; roomMessages is in insertion
// (oldest first) order.
func (m *mockStore) GetRoomMessages(_ context.Context, roomID uuid.UUID, before *uuid.UUID, limit int) ([]store.RoomMessage, bool, error) {
	msgs := m.roomMessages[roomID]
	end := len(msgs)
	if before != nil {
		end = slices.IndexFunc(msgs, func(msg store.RoomMessage) bool { return msg.ID == *before })
		if end < 0 {
			return nil, false, store.ErrNotFound
		}
	}
	start := max(end-limit, 0)
	return slices.Clone(msgs[start:end]), start > 0, nil
}

func (m *mockStore) CountRoomMessages(_ context.Context, roomID uuid.UUID) (int, error) {
	return len(m.roomMessages[roomID]), nil
}

func (m *mockStore) HideRoomMessage(_ context.Context, roomID, messageID uuid.UUID, audit taskoutbox.Task) error {
	if m.hideErr != nil {
		return m.hideErr
	}
	for _, msg := range m.roomMessages[roomID] {
		if msg.ID == messageID {
			m.hidden[messageID] = true
			m.tasks = append(m.tasks, audit)
			return nil
		}
	}
	return store.ErrNotFound
}

// RecordDMRead keeps one open window per (actor, conversation); tests that
// need a window to expire delete it from dmReadWindows.
func (m *mockStore) RecordDMRead(_ context.Context, actorID uuid.UUID, conversation string, newTask func(uuid.UUID, time.Time) (taskoutbox.Task, error)) (taskoutbox.Task, error) {
	if m.taskErr != nil {
		return taskoutbox.Task{}, m.taskErr
	}
	if m.dmReadWindows == nil {
		m.dmReadWindows = map[string]uuid.UUID{}
	}
	key := actorID.String() + "|" + conversation
	recordID, ok := m.dmReadWindows[key]
	if !ok {
		recordID = uuid.New()
		m.dmReadWindows[key] = recordID
	}
	t, err := newTask(recordID, time.Now())
	if err != nil {
		return taskoutbox.Task{}, err
	}
	m.tasks = append(m.tasks, t)
	return t, nil
}

// auditRecord decodes the i-th outbox task.
func (m *mockStore) auditRecord(t *testing.T, i int) events.AuditRecord {
	t.Helper()
	if len(m.tasks) <= i {
		t.Fatalf("expected at least %d audit tasks, got %d", i+1, len(m.tasks))
	}
	var rec events.AuditRecord
	if err := json.Unmarshal(m.tasks[i].Payload, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func (m *mockStore) ReportRoomMessage(_ context.Context, roomID, messageID uuid.UUID) error {
	if m.reportErr != nil {
		return m.reportErr
	}
	for _, msg := range m.roomMessages[roomID] {
		if msg.ID == messageID {
			m.reported[messageID] = true
			return nil
		}
	}
	return store.ErrNotFound
}

func (m *mockStore) IsRoomParticipant(_ context.Context, roomID, playerID uuid.UUID) (bool, error) {
	return m.participants[m.participantKey(roomID, playerID)], nil
}

func (m *mockStore) SaveDM(_ context.Context, senderID, receiverID uuid.UUID, content string, gif *store.MessageGif) (store.DirectMessage, error) {
	if m.saveDMErr != nil {
		return store.DirectMessage{}, m.saveDMErr
	}
	msg := store.DirectMessage{
		ID:         uuid.New(),
		SenderID:   senderID,
		ReceiverID: receiverID,
		Content:    content,
		Gif:        gif,
		CreatedAt:  time.Now(),
	}
	m.directMsgs = append(m.directMsgs, msg)
	return msg, nil
}

func (m *mockStore) GetDMHistory(_ context.Context, playerA, playerB uuid.UUID, before *uuid.UUID, limit int) ([]store.DirectMessage, error) {
	conv := []store.DirectMessage{} // the real store returns an empty page, never nil
	for _, msg := range m.directMsgs {
		if (msg.SenderID == playerA && msg.ReceiverID == playerB) ||
			(msg.SenderID == playerB && msg.ReceiverID == playerA) {
			conv = append(conv, msg)
		}
	}
	end := len(conv)
	if before != nil {
		end = slices.IndexFunc(conv, func(msg store.DirectMessage) bool { return msg.ID == *before })
		if end < 0 {
			return nil, store.ErrNotFound
		}
	}
	return conv[max(end-limit, 0):end], nil
}

func (m *mockStore) MarkDMRead(_ context.Context, messageID, receiverID uuid.UUID) (uuid.UUID, bool, error) {
	for i := range m.directMsgs {
		msg := &m.directMsgs[i]
		if msg.ID != messageID || msg.ReceiverID != receiverID || msg.ReadAt != nil {
			continue
		}
		now := time.Now()
		msg.ReadAt = &now
		m.readMessages[messageID] = true
		return msg.SenderID, true, nil
	}
	// Fall back to the legacy flag-only behavior for tests that don't seed
	// a matching DM — no publish should follow (marked=false).
	return uuid.Nil, false, nil
}

func (m *mockStore) MarkDMConversationRead(_ context.Context, receiverID, senderID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for i := range m.directMsgs {
		msg := &m.directMsgs[i]
		if msg.ReceiverID != receiverID || msg.SenderID != senderID || msg.ReadAt != nil {
			continue
		}
		now := time.Now()
		msg.ReadAt = &now
		m.readMessages[msg.ID] = true
		ids = append(ids, msg.ID)
	}
	return ids, nil
}

func (m *mockStore) GetUnreadDMCount(_ context.Context, playerID uuid.UUID) (int, error) {
	return m.unreadCounts[playerID], nil
}

func (m *mockStore) ListDMConversations(_ context.Context, _ uuid.UUID) ([]store.DMConversation, error) {
	return append([]store.DMConversation{}, m.conversations...), nil
}

func (m *mockStore) ReportDM(_ context.Context, messageID, _, _ uuid.UUID) error {
	m.reported[messageID] = true
	return nil
}

// --- mock user checker -------------------------------------------------------

// mockUserChecker answers CanSendDirectMessage like user-service would: a
// pair is allowed unless refuse names a reason for it. It records every call.
type mockUserChecker struct {
	refuse map[string]string // key: "sender:recipient" -> refusal reason
	err    error
	calls  []string // "sender:recipient" per call
}

func newMockUserChecker() *mockUserChecker {
	return &mockUserChecker{refuse: make(map[string]string)}
}

func (m *mockUserChecker) deny(sender, recipient uuid.UUID, reason string) {
	m.refuse[sender.String()+":"+recipient.String()] = reason
}

func (m *mockUserChecker) CanSendDirectMessage(_ context.Context, senderID, recipientID string) (bool, string, error) {
	key := senderID + ":" + recipientID
	m.calls = append(m.calls, key)
	if m.err != nil {
		return false, "", m.err
	}
	if reason, ok := m.refuse[key]; ok {
		return false, reason, nil
	}
	return true, "", nil
}

// --- helpers -----------------------------------------------------------------

func newTestRouter(st store.Store) http.Handler {
	return newTestRouterWithUC(st, newMockUserChecker())
}

func newTestRouterWithUC(st store.Store, uc UserChecker) http.Handler {
	// Stub publisher with nil redis — events logged but not published.
	pub := &Publisher{rdb: nil}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, pub, noopAuth, nil, "chat-service-test", uc, nil, nil, nil, nil)
}

// stubFlags implements featureflags.Checker without a real Unleash client.
type stubFlags struct{ flags map[string]bool }

func (s stubFlags) IsEnabled(name string, def bool) bool {
	if v, ok := s.flags[name]; ok {
		return v
	}
	return def
}

func newTestRouterWithFlags(st store.Store, uc UserChecker, flags map[string]bool) http.Handler {
	pub := &Publisher{rdb: nil}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, pub, noopAuth, nil, "chat-service-test", uc, stubFlags{flags: flags}, nil, nil, nil)
}

func withAuth(r *http.Request, playerID uuid.UUID, role string) *http.Request {
	ctx := sharedmw.ContextWithPlayer(r.Context(), playerID, "testuser", role)
	return r.WithContext(ctx)
}

func postJSONAs(t *testing.T, handler http.Handler, path string, playerID uuid.UUID, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req = withAuth(req, playerID, role)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func getJSONAs(t *testing.T, handler http.Handler, path string, playerID uuid.UUID, role string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = withAuth(req, playerID, role)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func deleteJSONAs(t *testing.T, handler http.Handler, path string, playerID uuid.UUID, role string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	req = withAuth(req, playerID, role)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode response: %v (body: %s)", err, rec.Body.String())
	}
	return v
}

// --- room message tests ------------------------------------------------------

func TestSendRoomMessage(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, map[string]string{
		"content": "hello room",
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	msgs := st.roomMessages[roomID]
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message stored, got %d", len(msgs))
	}
	if msgs[0].Content != "hello room" {
		t.Errorf("expected content 'hello room', got %q", msgs[0].Content)
	}
}

func TestSendRoomMessage_FlagDisabled_Returns503(t *testing.T) {
	// chat-enabled = false → send rejected with 503 chat_disabled, regardless
	// of participant state or content validity.
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true

	router := newTestRouterWithFlags(st, nil, map[string]bool{FlagChatEnabled: false})
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, map[string]string{
		"content": "hi",
	})

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 with flag OFF, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"error":"chat_disabled"`) {
		t.Errorf("expected chat_disabled in body, got %s", rec.Body.String())
	}
	if len(st.roomMessages[roomID]) != 0 {
		t.Error("flag-disabled send should not have reached the store")
	}
}

func TestGetRoomMessages_FlagDisabled_StillWorks(t *testing.T) {
	// Reads are not gated — an operator muted chat should still be able to
	// inspect history for moderation.
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true

	router := newTestRouterWithFlags(st, nil, map[string]bool{FlagChatEnabled: false})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/rooms/"+roomID.String()+"/messages", nil)
	req = withAuth(req, playerID, sharedmw.RolePlayer)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on read with flag OFF, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSendRoomMessage_SpectatorBlocked(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	// NOT adding to participants — spectator

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for spectator, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSendRoomMessage_EmptyContent(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer, map[string]string{
		"content": "",
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for empty content, got %d", rec.Code)
	}
}

func TestGetRoomMessages(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	st.roomMessages[roomID] = []store.RoomMessage{
		{ID: uuid.New(), RoomID: roomID, PlayerID: playerID, Content: "msg1", CreatedAt: time.Now()},
		{ID: uuid.New(), RoomID: roomID, PlayerID: playerID, Content: "msg2", CreatedAt: time.Now()},
	}

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages", playerID, sharedmw.RolePlayer)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp struct {
		Items []store.RoomMessage `json:"items"`
		Total int                 `json:"total"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Errorf("expected 2 messages, got %d", len(resp.Items))
	}
	if resp.Total != 2 {
		t.Errorf("expected total=2, got %d", resp.Total)
	}
}

// The first page is the newest messages, oldest first; before pages back.
func TestGetRoomMessages_NewestPageAndCursor(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	for i := range 5 {
		st.roomMessages[roomID] = append(st.roomMessages[roomID], store.RoomMessage{
			ID: uuid.New(), RoomID: roomID, PlayerID: playerID, Content: "m" + strconv.Itoa(i), CreatedAt: time.Now(),
		})
	}
	router := newTestRouter(st)
	type page struct {
		Items   []store.RoomMessage `json:"items"`
		Total   int                 `json:"total"`
		HasMore bool                `json:"has_more"`
	}
	get := func(query string) page {
		t.Helper()
		rec := getJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages"+query, playerID, sharedmw.RolePlayer)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", query, rec.Code)
		}
		return decodeResponse[page](t, rec)
	}
	contents := func(p page) string {
		var c []string
		for _, m := range p.Items {
			c = append(c, m.Content)
		}
		return strings.Join(c, ",")
	}

	newest := get("?limit=2")
	if contents(newest) != "m3,m4" || !newest.HasMore || newest.Total != 5 {
		t.Fatalf("newest page: %q has_more=%v total=%d", contents(newest), newest.HasMore, newest.Total)
	}
	older := get("?limit=2&before=" + newest.Items[0].ID.String())
	if contents(older) != "m1,m2" || !older.HasMore {
		t.Fatalf("older page: %q has_more=%v", contents(older), older.HasMore)
	}
	oldest := get("?limit=2&before=" + older.Items[0].ID.String())
	if contents(oldest) != "m0" || oldest.HasMore {
		t.Fatalf("oldest page: %q has_more=%v", contents(oldest), oldest.HasMore)
	}
}

func TestGetRoomMessages_InvalidCursor(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	router := newTestRouter(st)
	for _, before := range []string{"not-a-uuid", uuid.NewString()} {
		rec := getJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages?before="+before, playerID, sharedmw.RolePlayer)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("before=%s: expected 400, got %d", before, rec.Code)
		}
	}
}

func TestHideRoomMessage_ManagerOnly(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	msg, _ := st.SaveRoomMessage(context.Background(), roomID, playerID, "bad", nil)
	messageID := msg.ID

	router := newTestRouter(st)

	// Player role should be forbidden
	rec := deleteJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+messageID.String(), playerID, sharedmw.RolePlayer)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for player role, got %d", rec.Code)
	}

	if len(st.tasks) != 0 {
		t.Fatal("a refused hide must not be audited")
	}

	// Manager role should succeed
	rec = deleteJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+messageID.String(), playerID, sharedmw.RoleManager)
	if rec.Code != http.StatusNoContent {
		t.Errorf("expected 204 for manager, got %d: %s", rec.Code, rec.Body.String())
	}
	// The hide commits with its audit:record task.
	rec2 := st.auditRecord(t, 0)
	if rec2.Service != "chat-service" || rec2.ActorID != playerID.String() || rec2.Action != "message_hidden" ||
		rec2.TargetType != "room_message" || rec2.TargetID != messageID.String() || rec2.Details["room_id"] != roomID.String() {
		t.Fatalf("unexpected audit record: %+v", rec2)
	}
}

func TestHideRoomMessage_WrongRoomNotFound(t *testing.T) {
	st := newMockStore()
	roomA, roomB := uuid.New(), uuid.New()
	msg, _ := st.SaveRoomMessage(context.Background(), roomA, uuid.New(), "bad", nil)

	router := newTestRouter(st)
	rec := deleteJSONAs(t, router, "/api/v1/rooms/"+roomB.String()+"/messages/"+msg.ID.String(), uuid.New(), sharedmw.RoleManager)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	if st.hidden[msg.ID] {
		t.Fatal("message hidden through another room")
	}
}

// --- DM tests ----------------------------------------------------------------

func TestSendDM(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	receiver := uuid.New()

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
		"content": "hey",
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	if len(st.directMsgs) != 1 {
		t.Fatalf("expected 1 DM stored, got %d", len(st.directMsgs))
	}
	if st.directMsgs[0].SenderID != sender {
		t.Errorf("expected sender %s, got %s", sender, st.directMsgs[0].SenderID)
	}
}

func TestSendDM_ToSelf(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/players/"+playerID.String()+"/dm", playerID, sharedmw.RolePlayer, map[string]string{
		"content": "talking to myself",
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for self-DM, got %d", rec.Code)
	}
}

func TestGetDMHistory(t *testing.T) {
	st := newMockStore()
	playerA := uuid.New()
	playerB := uuid.New()
	st.directMsgs = []store.DirectMessage{
		{ID: uuid.New(), SenderID: playerA, ReceiverID: playerB, Content: "hi", CreatedAt: time.Now()},
		{ID: uuid.New(), SenderID: playerB, ReceiverID: playerA, Content: "hey", CreatedAt: time.Now()},
	}

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerA.String()+"/dm/"+playerB.String(), playerA, sharedmw.RolePlayer)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	msgs := decodeResponse[[]store.DirectMessage](t, rec)
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages, got %d", len(msgs))
	}
}

func TestGetDMHistory_NewestPageAndCursor(t *testing.T) {
	st := newMockStore()
	playerA := uuid.New()
	playerB := uuid.New()
	for i := range 3 {
		st.directMsgs = append(st.directMsgs, store.DirectMessage{
			ID: uuid.New(), SenderID: playerA, ReceiverID: playerB, Content: "dm" + strconv.Itoa(i), CreatedAt: time.Now(),
		})
	}
	router := newTestRouter(st)
	base := "/api/v1/players/" + playerA.String() + "/dm/" + playerB.String()

	rec := getJSONAs(t, router, base+"?limit=2", playerA, sharedmw.RolePlayer)
	newest := decodeResponse[[]store.DirectMessage](t, rec)
	if len(newest) != 2 || newest[0].Content != "dm1" || newest[1].Content != "dm2" {
		t.Fatalf("newest page: %+v", newest)
	}
	rec = getJSONAs(t, router, base+"?limit=2&before="+newest[0].ID.String(), playerA, sharedmw.RolePlayer)
	older := decodeResponse[[]store.DirectMessage](t, rec)
	if len(older) != 1 || older[0].Content != "dm0" {
		t.Fatalf("older page: %+v", older)
	}
	rec = getJSONAs(t, router, base+"?before=not-a-uuid", playerA, sharedmw.RolePlayer)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed cursor: expected 400, got %d", rec.Code)
	}
}

func TestGetDMHistory_Forbidden(t *testing.T) {
	st := newMockStore()
	playerA := uuid.New()
	playerB := uuid.New()
	intruder := uuid.New()

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerA.String()+"/dm/"+playerB.String(), intruder, sharedmw.RolePlayer)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-participant, got %d", rec.Code)
	}
}

func TestGetDMHistory_OwnerCanView(t *testing.T) {
	st := newMockStore()
	playerA := uuid.New()
	playerB := uuid.New()
	owner := uuid.New()

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerA.String()+"/dm/"+playerB.String(), owner, sharedmw.RoleOwner)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for owner, got %d", rec.Code)
	}
	// Reading someone else's conversation is audited, keyed by the sorted pair.
	got := st.auditRecord(t, 0)
	first, second := playerA.String(), playerB.String()
	if second < first {
		first, second = second, first
	}
	if got.Action != "dm_read" || got.ActorID != owner.String() || got.TargetType != "dm_conversation" ||
		got.TargetID != first+":"+second {
		t.Fatalf("unexpected audit record: %+v", got)
	}
}

// Every page of one owner access carries the same record ID (one audit row,
// folded by user-service); each page is still its own outbox task, and a
// different conversation or a new window gets a new record ID.
func TestGetDMHistory_OwnerPagesShareOneRecord(t *testing.T) {
	st := newMockStore()
	playerA, playerB, playerC := uuid.New(), uuid.New(), uuid.New()
	owner := uuid.New()
	router := newTestRouter(st)
	read := func(a, b uuid.UUID, limit int) {
		t.Helper()
		path := "/api/v1/players/" + a.String() + "/dm/" + b.String() + "?limit=" + strconv.Itoa(limit)
		if rec := getJSONAs(t, router, path, owner, sharedmw.RoleOwner); rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
	}

	read(playerA, playerB, 50)
	read(playerA, playerB, 20)
	read(playerB, playerA, 50) // same conversation from the other side
	read(playerA, playerC, 50)
	if len(st.tasks) != 4 {
		t.Fatalf("want one outbox task per page, got %d", len(st.tasks))
	}
	ids := map[uuid.UUID]bool{}
	for _, task := range st.tasks {
		ids[task.EventID] = true
	}
	if len(ids) != 4 {
		t.Fatalf("outbox task IDs must be unique, got %d distinct", len(ids))
	}
	conv := st.auditRecord(t, 0).EventID
	for i := 1; i < 3; i++ {
		if got := st.auditRecord(t, i).EventID; got != conv {
			t.Fatalf("page %d event_id %s, want the access's %s", i+1, got, conv)
		}
	}
	if st.auditRecord(t, 3).EventID == conv {
		t.Fatal("another conversation must get its own record")
	}

	clear(st.dmReadWindows) // window expired
	read(playerA, playerB, 50)
	if st.auditRecord(t, 4).EventID == conv {
		t.Fatal("a read after the window must start a new record")
	}
}

// A participant reading their own conversation is not an admin action.
func TestGetDMHistory_ParticipantIsNotAudited(t *testing.T) {
	st := newMockStore()
	playerA, playerB := uuid.New(), uuid.New()
	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerA.String()+"/dm/"+playerB.String(), playerA, sharedmw.RoleOwner)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if len(st.tasks) != 0 {
		t.Fatalf("own conversation must not be audited, got %d tasks", len(st.tasks))
	}
}

// When the audit row cannot be written, the owner does not get the messages.
func TestGetDMHistory_OwnerReadFailsClosedWithoutAudit(t *testing.T) {
	st := newMockStore()
	st.taskErr = errors.New("db down")
	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+uuid.NewString()+"/dm/"+uuid.NewString(), uuid.New(), sharedmw.RoleOwner)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetUnreadDMCount(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.unreadCounts[playerID] = 5

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerID.String()+"/dm/unread", playerID, sharedmw.RolePlayer)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := decodeResponse[map[string]int](t, rec)
	if body["count"] != 5 {
		t.Errorf("expected count 5, got %d", body["count"])
	}
}

func TestGetUnreadDMCount_ForbiddenForOthers(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	otherID := uuid.New()

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerID.String()+"/dm/unread", otherID, sharedmw.RolePlayer)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

// --- conversations -----------------------------------------------------------

func TestListDMConversations(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerID.String()+"/dm/conversations", playerID, sharedmw.RolePlayer)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	resp := decodeResponse[[]store.DMConversation](t, rec)
	if len(resp) != 0 {
		t.Errorf("expected 0 conversations, got %d", len(resp))
	}
}

func TestListDMConversations_Forbidden(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	otherID := uuid.New()

	router := newTestRouter(st)
	rec := getJSONAs(t, router, "/api/v1/players/"+playerID.String()+"/dm/conversations", otherID, sharedmw.RolePlayer)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

// --- mark DM read ------------------------------------------------------------

func TestMarkDMRead(t *testing.T) {
	st := newMockStore()
	caller := uuid.New()
	messageID := uuid.New()

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/dm/"+messageID.String()+"/read", caller, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestMarkDMRead_NotifiesSenderChannel(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	reader := uuid.New()
	messageID := uuid.New()

	// Seed a real DM so MarkDMRead returns the sender.
	st.directMsgs = append(st.directMsgs, store.DirectMessage{
		ID:         messageID,
		SenderID:   sender,
		ReceiverID: reader,
		Content:    "hey",
		CreatedAt:  time.Now(),
	})

	// Wire a real Publisher against miniredis and subscribe to both channels.
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	pub := NewPublisher(rdb)

	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, pub, noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil)

	ctx := context.Background()
	senderSub := rdb.Subscribe(ctx, "ws:player:"+sender.String())
	readerSub := rdb.Subscribe(ctx, "ws:player:"+reader.String())
	defer senderSub.Close()
	defer readerSub.Close()
	if _, err := senderSub.Receive(ctx); err != nil {
		t.Fatalf("senderSub ready: %v", err)
	}
	if _, err := readerSub.Receive(ctx); err != nil {
		t.Fatalf("readerSub ready: %v", err)
	}

	rec := postJSONAs(t, router, "/api/v1/dm/"+messageID.String()+"/read", reader, sharedmw.RolePlayer, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	// Reader's own channel must NOT get the event — that was the bug.
	select {
	case msg := <-readerSub.Channel():
		t.Fatalf("dm_read leaked to reader channel: %s", msg.Payload)
	case <-time.After(50 * time.Millisecond):
	}

	// Sender's channel must receive the dm_read event.
	select {
	case msg := <-senderSub.Channel():
		// Player channels carry the raw event (ws-gateway forwards it as is).
		var evt event
		if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
			t.Fatalf("unmarshal event: %v", err)
		}
		if evt.Type != eventDMRead {
			t.Errorf("event type: got %q, want %q", evt.Type, eventDMRead)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("sender channel did not receive dm_read within 500ms")
	}
}

// --- mark DM conversation read ------------------------------------------------

func TestMarkDMConversationRead_MarksEveryUnreadMessage(t *testing.T) {
	st := newMockStore()
	reader := uuid.New()
	sender := uuid.New()
	third := uuid.New()
	// More unread messages than a history page, plus one the reader sent and
	// one from another conversation, which must stay as they are.
	for i := range 60 {
		st.directMsgs = append(st.directMsgs, store.DirectMessage{
			ID: uuid.New(), SenderID: sender, ReceiverID: reader,
			Content: "m" + strconv.Itoa(i), CreatedAt: time.Now(),
		})
	}
	own := store.DirectMessage{ID: uuid.New(), SenderID: reader, ReceiverID: sender, CreatedAt: time.Now()}
	other := store.DirectMessage{ID: uuid.New(), SenderID: third, ReceiverID: reader, CreatedAt: time.Now()}
	st.directMsgs = append(st.directMsgs, own, other)

	router := newTestRouter(st)
	path := "/api/v1/players/" + reader.String() + "/dm/" + sender.String() + "/read"
	rec := postJSONAs(t, router, path, reader, sharedmw.RolePlayer, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	for _, msg := range st.directMsgs {
		want := msg.SenderID == sender && msg.ReceiverID == reader
		if (msg.ReadAt != nil) != want {
			t.Errorf("message from %s to %s: read=%v, want %v", msg.SenderID, msg.ReceiverID, msg.ReadAt != nil, want)
		}
	}
}

func TestMarkDMConversationRead_ForbiddenForOthers(t *testing.T) {
	st := newMockStore()
	reader := uuid.New()
	sender := uuid.New()
	st.directMsgs = append(st.directMsgs, store.DirectMessage{
		ID: uuid.New(), SenderID: sender, ReceiverID: reader, CreatedAt: time.Now(),
	})

	router := newTestRouter(st)
	path := "/api/v1/players/" + reader.String() + "/dm/" + sender.String() + "/read"
	// The sender, and an owner, cannot clear the reader's unread messages.
	for _, tc := range []struct {
		caller uuid.UUID
		role   string
	}{{sender, sharedmw.RolePlayer}, {uuid.New(), sharedmw.RoleOwner}} {
		rec := postJSONAs(t, router, path, tc.caller, tc.role, nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("caller %s (%s): expected 403, got %d", tc.caller, tc.role, rec.Code)
		}
	}
	if st.directMsgs[0].ReadAt != nil {
		t.Error("message marked read by a forbidden caller")
	}
}

func TestMarkDMConversationRead_NotifiesSender(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	reader := uuid.New()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	for _, id := range ids {
		st.directMsgs = append(st.directMsgs, store.DirectMessage{
			ID: id, SenderID: sender, ReceiverID: reader, CreatedAt: time.Now(),
		})
	}

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, NewPublisher(rdb), noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil)

	ctx := context.Background()
	senderSub := rdb.Subscribe(ctx, "ws:player:"+sender.String())
	defer senderSub.Close()
	if _, err := senderSub.Receive(ctx); err != nil {
		t.Fatalf("senderSub ready: %v", err)
	}

	path := "/api/v1/players/" + reader.String() + "/dm/" + sender.String() + "/read"
	if rec := postJSONAs(t, router, path, reader, sharedmw.RolePlayer, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	got := map[string]bool{}
	for range ids {
		select {
		case msg := <-senderSub.Channel():
			var evt struct {
				Type    eventType `json:"type"`
				Payload struct {
					MessageID string `json:"message_id"`
				} `json:"payload"`
			}
			if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
				t.Fatalf("unmarshal event: %v", err)
			}
			if evt.Type != eventDMRead {
				t.Errorf("event type: got %q, want %q", evt.Type, eventDMRead)
			}
			got[evt.Payload.MessageID] = true
		case <-time.After(500 * time.Millisecond):
			t.Fatal("sender channel did not receive dm_read within 500ms")
		}
	}
	for _, id := range ids {
		if !got[id.String()] {
			t.Errorf("no dm_read for %s", id)
		}
	}
}

// --- report room message -----------------------------------------------------

func TestReportRoomMessage(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true
	msg, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "bad", nil)
	messageID := msg.ID

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+messageID.String()+"/report", playerID, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	if !st.reported[messageID] {
		t.Error("expected message to be reported")
	}
}

func TestReportRoomMessage_OtherRoomNotFound(t *testing.T) {
	st := newMockStore()
	roomA, roomB := uuid.New(), uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomB, playerID)] = true
	msg, _ := st.SaveRoomMessage(context.Background(), roomA, uuid.New(), "bad", nil)

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomB.String()+"/messages/"+msg.ID.String()+"/report", playerID, sharedmw.RolePlayer, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	if st.reported[msg.ID] {
		t.Fatal("message of another room was reported")
	}
}

func TestReportRoomMessage_StoreFailure(t *testing.T) {
	st := newMockStore()
	st.reportErr = errors.New("db down")
	roomID, playerID := uuid.New(), uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+uuid.NewString()+"/report", playerID, sharedmw.RolePlayer, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}
}

// --- report DM ---------------------------------------------------------------

func TestReportDM(t *testing.T) {
	st := newMockStore()
	playerA := uuid.New()
	playerB := uuid.New()
	messageID := uuid.New()

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/players/"+playerA.String()+"/dm/"+playerB.String()+"/report", playerA, sharedmw.RolePlayer, map[string]string{
		"message_id": messageID.String(),
	})

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	if !st.reported[messageID] {
		t.Error("expected DM to be reported")
	}
}

func TestReportDM_Forbidden(t *testing.T) {
	st := newMockStore()
	playerA := uuid.New()
	playerB := uuid.New()
	intruder := uuid.New()
	messageID := uuid.New()

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/players/"+playerA.String()+"/dm/"+playerB.String()+"/report", intruder, sharedmw.RolePlayer, map[string]string{
		"message_id": messageID.String(),
	})

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rec.Code)
	}
}

// --- send DM edge cases ------------------------------------------------------

func TestSendDM_EmptyContent(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	receiver := uuid.New()

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
		"content": "",
	})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for empty content, got %d", rec.Code)
	}
}

// --- DM permission gate (user-service CanSendDirectMessage) -------------------

func TestSendDM_PermissionRefused(t *testing.T) {
	cases := []struct {
		reason  string
		wantMsg string
	}{
		{DMDeniedNobody, "player does not accept direct messages"},
		{DMDeniedFriendsOnly, "player only accepts DMs from friends"},
		{DMDeniedBlocked, "cannot send a direct message to this player"},
		{"something_new", "cannot send a direct message to this player"},
	}
	for _, tc := range cases {
		t.Run(tc.reason, func(t *testing.T) {
			st := newMockStore()
			sender, receiver := uuid.New(), uuid.New()
			uc := newMockUserChecker()
			uc.deny(sender, receiver, tc.reason)

			router := newTestRouterWithUC(st, uc)
			rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
				"content": "hello",
			})

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["error"] != tc.wantMsg {
				t.Errorf("error = %q, want %q", body["error"], tc.wantMsg)
			}
			if len(st.directMsgs) != 0 {
				t.Errorf("expected no DM stored, got %d", len(st.directMsgs))
			}
		})
	}
}

func TestSendDM_PermissionAllowed_AsksForSenderAndRecipient(t *testing.T) {
	st := newMockStore()
	sender, receiver := uuid.New(), uuid.New()
	uc := newMockUserChecker()

	router := newTestRouterWithUC(st, uc)
	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.directMsgs) != 1 {
		t.Errorf("expected 1 DM stored, got %d", len(st.directMsgs))
	}
	want := sender.String() + ":" + receiver.String()
	if len(uc.calls) != 1 || uc.calls[0] != want {
		t.Errorf("calls = %v, want [%s]", uc.calls, want)
	}
}

// Without an answer from user-service the DM is refused with 503 and not
// stored: the gate fails closed.
func TestSendDM_UserServiceUnavailable_FailsClosed(t *testing.T) {
	st := newMockStore()
	uc := newMockUserChecker()
	uc.err = errors.New("user-service down")

	router := newTestRouterWithUC(st, uc)
	rec := postJSONAs(t, router, "/api/v1/players/"+uuid.NewString()+"/dm", uuid.New(), sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 when user-service fails, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.directMsgs) != 0 {
		t.Errorf("expected no DM stored, got %d", len(st.directMsgs))
	}
}

func TestSendDM_NoUserChecker_FailsClosed(t *testing.T) {
	st := newMockStore()
	router := newTestRouterWithUC(st, nil)
	rec := postJSONAs(t, router, "/api/v1/players/"+uuid.NewString()+"/dm", uuid.New(), sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 without a user checker, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.directMsgs) != 0 {
		t.Errorf("expected no DM stored, got %d", len(st.directMsgs))
	}
}

// Maintenance mode lets admins hide room messages and nothing else here.
func TestIsModerationRoute(t *testing.T) {
	room, msg := uuid.NewString(), uuid.NewString()
	cases := []struct {
		method, path string
		want         bool
	}{
		{http.MethodDelete, "/api/v1/rooms/" + room + "/messages/" + msg, true},
		{http.MethodPost, "/api/v1/rooms/" + room + "/messages", false},
		{http.MethodPost, "/api/v1/rooms/" + room + "/messages/" + msg + "/report", false},
		{http.MethodDelete, "/api/v1/rooms/" + room + "/messages/" + msg + "/x", false},
		{http.MethodPost, "/api/v1/players/" + room + "/dm", false},
	}
	for _, tc := range cases {
		if got := IsModerationRoute(httptest.NewRequest(tc.method, tc.path, nil)); got != tc.want {
			t.Errorf("%s %s: got %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}

// Hides are budgeted per admin: past the limit the hide answers 429 and the
// message stays visible.
func TestHideRoomMessage_RateLimited(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_MESSAGE_HIDE_PER_HOUR", "1")
	st := newMockStore()
	roomID := uuid.New()
	first, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "bad", nil)
	second, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "worse", nil)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, NewPublisher(rdb), noopAuth, nil, "chat-service-test", nil, nil, sharedmw.NewActorLimiter(rdb, "chat-service"), nil, nil)
	admin := uuid.New()

	if rec := deleteJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+first.ID.String(), admin, sharedmw.RoleManager); rec.Code != http.StatusNoContent {
		t.Fatalf("first hide: got %d", rec.Code)
	}
	rec := deleteJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+second.ID.String(), admin, sharedmw.RoleManager)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second hide: got %d, want 429", rec.Code)
	}
	if st.hidden[second.ID] {
		t.Fatal("a rate-limited hide must not hide the message")
	}
}

// A hide whose transaction fails may still have committed, so it spends the
// admin's budget: the status code alone never refunds.
func TestHideRoomMessage_FailedHideConsumesBudget(t *testing.T) {
	t.Setenv("ADMIN_RATE_LIMIT_MESSAGE_HIDE_PER_HOUR", "1")
	st := newMockStore()
	roomID := uuid.New()
	msg, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "bad", nil)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, NewPublisher(rdb), noopAuth, nil, "chat-service-test", nil, nil, sharedmw.NewActorLimiter(rdb, "chat-service"), nil, nil)
	admin := uuid.New()
	path := "/api/v1/rooms/" + roomID.String() + "/messages/" + msg.ID.String()

	st.hideErr = errors.New("connection reset during commit")
	if rec := deleteJSONAs(t, router, path, admin, sharedmw.RoleManager); rec.Code != http.StatusInternalServerError {
		t.Fatalf("failed hide: got %d, want 500", rec.Code)
	}
	st.hideErr = nil
	if rec := deleteJSONAs(t, router, path, admin, sharedmw.RoleManager); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("retry: got %d, want 429", rec.Code)
	}
}
