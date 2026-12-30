package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	allowDMs      map[uuid.UUID]string // playerID → "anyone" | "friends_only" | "nobody"
	tasks         []taskoutbox.Task    // task_outbox rows (audit:record)
	taskErr       error
	dmReadWindows map[string]uuid.UUID // "actor|conversation" → open record ID
	hideErr       error                // HideRoomMessage fails with it
}

func newMockStore() *mockStore {
	return &mockStore{
		roomMessages: make(map[uuid.UUID][]store.RoomMessage),
		participants: make(map[string]bool),
		hidden:       make(map[uuid.UUID]bool),
		reported:     make(map[uuid.UUID]bool),
		readMessages: make(map[uuid.UUID]bool),
		unreadCounts: make(map[uuid.UUID]int),
		allowDMs:     make(map[uuid.UUID]string),
	}
}

func (m *mockStore) participantKey(roomID, playerID uuid.UUID) string {
	return roomID.String() + ":" + playerID.String()
}

func (m *mockStore) SaveRoomMessage(_ context.Context, roomID, playerID uuid.UUID, content string) (store.RoomMessage, error) {
	msg := store.RoomMessage{
		ID:        uuid.New(),
		RoomID:    roomID,
		PlayerID:  playerID,
		Content:   content,
		CreatedAt: time.Now(),
	}
	m.roomMessages[roomID] = append(m.roomMessages[roomID], msg)
	return msg, nil
}

func (m *mockStore) GetRoomMessages(_ context.Context, roomID uuid.UUID, limit, offset int) ([]store.RoomMessage, error) {
	msgs := m.roomMessages[roomID]
	if offset > len(msgs) {
		return []store.RoomMessage{}, nil
	}
	msgs = msgs[offset:]
	if limit < len(msgs) {
		msgs = msgs[:limit]
	}
	return msgs, nil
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

func (m *mockStore) ReportRoomMessage(_ context.Context, messageID uuid.UUID) error {
	m.reported[messageID] = true
	return nil
}

func (m *mockStore) IsRoomParticipant(_ context.Context, roomID, playerID uuid.UUID) (bool, error) {
	return m.participants[m.participantKey(roomID, playerID)], nil
}

func (m *mockStore) SaveDM(_ context.Context, senderID, receiverID uuid.UUID, content string) (store.DirectMessage, error) {
	if m.saveDMErr != nil {
		return store.DirectMessage{}, m.saveDMErr
	}
	msg := store.DirectMessage{
		ID:         uuid.New(),
		SenderID:   senderID,
		ReceiverID: receiverID,
		Content:    content,
		CreatedAt:  time.Now(),
	}
	m.directMsgs = append(m.directMsgs, msg)
	return msg, nil
}

func (m *mockStore) GetDMHistory(_ context.Context, playerA, playerB uuid.UUID, limit, offset int) ([]store.DirectMessage, error) {
	var result []store.DirectMessage
	for _, msg := range m.directMsgs {
		if (msg.SenderID == playerA && msg.ReceiverID == playerB) ||
			(msg.SenderID == playerB && msg.ReceiverID == playerA) {
			result = append(result, msg)
		}
	}
	return result, nil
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

func (m *mockStore) GetUnreadDMCount(_ context.Context, playerID uuid.UUID) (int, error) {
	return m.unreadCounts[playerID], nil
}

func (m *mockStore) ListDMConversations(_ context.Context, _ uuid.UUID) ([]store.DMConversation, error) {
	return []store.DMConversation{}, nil
}

func (m *mockStore) ReportDM(_ context.Context, messageID, _, _ uuid.UUID) error {
	m.reported[messageID] = true
	return nil
}

func (m *mockStore) GetAllowDMs(_ context.Context, playerID uuid.UUID) (string, error) {
	if v, ok := m.allowDMs[playerID]; ok {
		return v, nil
	}
	return "anyone", nil
}

// --- mock user checker -------------------------------------------------------

type mockUserChecker struct {
	status map[string]string // key: "playerA:playerB", symmetric
	err    error
}

func newMockUserChecker() *mockUserChecker {
	return &mockUserChecker{status: make(map[string]string)}
}

func (m *mockUserChecker) set(a, b uuid.UUID, status string) {
	m.status[a.String()+":"+b.String()] = status
	m.status[b.String()+":"+a.String()] = status
}

func (m *mockUserChecker) addFriendship(a, b uuid.UUID) { m.set(a, b, "accepted") }

func (m *mockUserChecker) FriendshipStatus(_ context.Context, playerAID, playerBID string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	if s, ok := m.status[playerAID+":"+playerBID]; ok {
		return s, nil
	}
	return "none", nil
}

// --- helpers -----------------------------------------------------------------

func newTestRouter(st store.Store) http.Handler {
	return newTestRouterWithUC(st, newMockUserChecker())
}

func newTestRouterWithUC(st store.Store, uc UserChecker) http.Handler {
	// Stub publisher with nil redis — events logged but not published.
	pub := &Publisher{rdb: nil}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, pub, noopAuth, nil, "chat-service-test", uc, nil, nil)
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
	return NewRouter(st, pub, noopAuth, nil, "chat-service-test", uc, stubFlags{flags: flags}, nil)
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

func TestHideRoomMessage_ManagerOnly(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	playerID := uuid.New()
	msg, _ := st.SaveRoomMessage(context.Background(), roomID, playerID, "bad")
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
	msg, _ := st.SaveRoomMessage(context.Background(), roomA, uuid.New(), "bad")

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
	read := func(a, b uuid.UUID, offset int) {
		t.Helper()
		path := "/api/v1/players/" + a.String() + "/dm/" + b.String() + "?limit=50&offset=" + strconv.Itoa(offset)
		if rec := getJSONAs(t, router, path, owner, sharedmw.RoleOwner); rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
	}

	read(playerA, playerB, 0)
	read(playerA, playerB, 50)
	read(playerB, playerA, 100) // same conversation from the other side
	read(playerA, playerC, 0)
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
	read(playerA, playerB, 0)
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
	router := NewRouter(st, pub, noopAuth, nil, "chat-service-test", nil, nil, nil)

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

// --- report room message -----------------------------------------------------

func TestReportRoomMessage(t *testing.T) {
	st := newMockStore()
	roomID := uuid.New()
	messageID := uuid.New()
	playerID := uuid.New()
	st.participants[st.participantKey(roomID, playerID)] = true

	router := newTestRouter(st)
	rec := postJSONAs(t, router, "/api/v1/rooms/"+roomID.String()+"/messages/"+messageID.String()+"/report", playerID, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}

	if !st.reported[messageID] {
		t.Error("expected message to be reported")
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

// --- friends-only DM gate ----------------------------------------------------

func TestSendDM_AllowDMs_Nobody(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	receiver := uuid.New()
	st.allowDMs[receiver] = "nobody"

	router := newTestRouterWithUC(st, newMockUserChecker())
	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for nobody, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSendDM_FriendsOnly_NotFriend(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	receiver := uuid.New()
	st.allowDMs[receiver] = "friends_only"

	uc := newMockUserChecker() // no friendship added
	router := newTestRouterWithUC(st, uc)
	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-friend, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSendDM_FriendsOnly_IsFriend(t *testing.T) {
	st := newMockStore()
	sender := uuid.New()
	receiver := uuid.New()
	st.allowDMs[receiver] = "friends_only"

	uc := newMockUserChecker()
	uc.addFriendship(sender, receiver)

	router := newTestRouterWithUC(st, uc)
	rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
		"content": "hello friend",
	})

	if rec.Code != http.StatusCreated {
		t.Errorf("expected 201 for friend, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.directMsgs) != 1 {
		t.Errorf("expected 1 DM stored, got %d", len(st.directMsgs))
	}
}

// --- block gate --------------------------------------------------------------

// A block in either direction stops DMs, even when the receiver accepts DMs
// from anyone.
func TestSendDM_Blocked_EitherDirection(t *testing.T) {
	for _, allow := range []string{"anyone", "friends_only"} {
		t.Run(allow, func(t *testing.T) {
			st := newMockStore()
			sender := uuid.New()
			receiver := uuid.New()
			st.allowDMs[receiver] = allow

			uc := newMockUserChecker()
			uc.set(sender, receiver, "blocked")

			router := newTestRouterWithUC(st, uc)
			rec := postJSONAs(t, router, "/api/v1/players/"+receiver.String()+"/dm", sender, sharedmw.RolePlayer, map[string]string{
				"content": "hello",
			})

			if rec.Code != http.StatusForbidden {
				t.Errorf("expected 403 for blocked pair, got %d: %s", rec.Code, rec.Body.String())
			}
			if len(st.directMsgs) != 0 {
				t.Errorf("expected no DM stored, got %d", len(st.directMsgs))
			}
		})
	}
}

func TestSendDM_RelationshipLookupFails_Rejects(t *testing.T) {
	st := newMockStore()
	uc := newMockUserChecker()
	uc.err = errors.New("user-service down")

	router := newTestRouterWithUC(st, uc)
	rec := postJSONAs(t, router, "/api/v1/players/"+uuid.NewString()+"/dm", uuid.New(), sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 when user-service fails, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.directMsgs) != 0 {
		t.Errorf("expected no DM stored, got %d", len(st.directMsgs))
	}
}

func TestSendDM_NoUserChecker_Rejects(t *testing.T) {
	st := newMockStore()
	router := newTestRouterWithUC(st, nil)
	rec := postJSONAs(t, router, "/api/v1/players/"+uuid.NewString()+"/dm", uuid.New(), sharedmw.RolePlayer, map[string]string{
		"content": "hello",
	})

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 without a user checker, got %d: %s", rec.Code, rec.Body.String())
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
	first, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "bad")
	second, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "worse")
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, NewPublisher(rdb), noopAuth, nil, "chat-service-test", nil, nil, sharedmw.NewActorLimiter(rdb, "chat-service"))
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
	msg, _ := st.SaveRoomMessage(context.Background(), roomID, uuid.New(), "bad")
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, NewPublisher(rdb), noopAuth, nil, "chat-service-test", nil, nil, sharedmw.NewActorLimiter(rdb, "chat-service"))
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
