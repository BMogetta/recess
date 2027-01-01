package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/taskoutbox"
	"github.com/recess/shared/testutil"
)

type testEnv struct {
	store store.Store
	// pool connects as the superuser, for seeding and assertions.
	pool *pgxpool.Pool
	// roleDSN logs in as chat-service's role, the one store uses.
	roleDSN string
}

// newTestEnv runs the store as chat-service's database role, so a query
// that needs a grant the role lacks fails here.
func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	roleDSN := testutil.NewServiceDSN(t, dsn, testutil.RoleChat)

	s, err := store.New(context.Background(), roleDSN)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("failed to connect pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return testEnv{store: s, pool: pool, roleDSN: roleDSN}
}

func (e testEnv) seedPlayer(t *testing.T, username string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO players (id, username) VALUES ($1, $2)`, id, username)
	if err != nil {
		t.Fatalf("seedPlayer: %v", err)
	}
	return id
}

func (e testEnv) seedRoom(t *testing.T, ownerID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	code := uuid.New().String()[:8]
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO rooms (id, code, game_id, owner_id, max_players) VALUES ($1, $2, 'tictactoe', $3, 2)`,
		id, code, ownerID)
	if err != nil {
		t.Fatalf("seedRoom: %v", err)
	}
	return id
}

func (e testEnv) addPlayerToRoom(t *testing.T, roomID, playerID uuid.UUID, seat int) {
	t.Helper()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO room_players (room_id, player_id, seat) VALUES ($1, $2, $3)`,
		roomID, playerID, seat)
	if err != nil {
		t.Fatalf("addPlayerToRoom: %v", err)
	}
}

// --- Room messages -----------------------------------------------------------

func TestSaveAndGetRoomMessages(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "alice")
	roomID := env.seedRoom(t, owner)

	msg, err := env.store.SaveRoomMessage(ctx, roomID, owner, "hello room", nil)
	if err != nil {
		t.Fatalf("SaveRoomMessage: %v", err)
	}
	if msg.Content != "hello room" {
		t.Errorf("expected 'hello room', got %q", msg.Content)
	}
	if msg.Hidden || msg.Reported {
		t.Error("expected hidden=false and reported=false")
	}

	messages, _, err := env.store.GetRoomMessages(ctx, roomID, nil, 100)
	if err != nil {
		t.Fatalf("GetRoomMessages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}
	if messages[0].ID != msg.ID {
		t.Errorf("message ID mismatch")
	}
}

// The first page is the newest messages, oldest first; the cursor walks back
// without overlap or gaps, also across equal timestamps, and stays inside
// the room.
func TestGetRoomMessagesPagesNewestFirst(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "carol")
	roomID := env.seedRoom(t, owner)
	var ids []uuid.UUID
	for i := range 5 {
		msg, err := env.store.SaveRoomMessage(ctx, roomID, owner, fmt.Sprintf("m%d", i), nil)
		if err != nil {
			t.Fatalf("SaveRoomMessage: %v", err)
		}
		ids = append(ids, msg.ID)
	}
	// m1..m3 share a timestamp: the id breaks the tie.
	if _, err := env.pool.Exec(ctx,
		`UPDATE room_messages SET created_at = (SELECT created_at FROM room_messages WHERE id = $1)
		 WHERE id = ANY($2)`, ids[1], []uuid.UUID{ids[2], ids[3]}); err != nil {
		t.Fatal(err)
	}

	var got []uuid.UUID
	var before *uuid.UUID
	for page := 0; ; page++ {
		messages, hasMore, err := env.store.GetRoomMessages(ctx, roomID, before, 2)
		if err != nil {
			t.Fatalf("GetRoomMessages page %d: %v", page, err)
		}
		if page == 0 && (len(messages) != 2 || messages[1].ID != ids[4]) {
			t.Fatalf("first page must end with the newest message, got %v", messages)
		}
		pageIDs := make([]uuid.UUID, 0, len(messages))
		for _, m := range messages {
			pageIDs = append(pageIDs, m.ID)
		}
		got = append(pageIDs, got...)
		if !hasMore {
			break
		}
		before = &messages[0].ID
	}
	if len(got) != len(ids) {
		t.Fatalf("paged %d messages, want %d", len(got), len(ids))
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("message %s on two pages", id)
		}
		seen[id] = true
	}
	if got[0] != ids[0] || got[len(got)-1] != ids[4] {
		t.Fatalf("pages out of order: %v", got)
	}

	other := env.seedRoom(t, owner)
	if _, _, err := env.store.GetRoomMessages(ctx, other, &ids[2], 2); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cursor from another room: got %v, want ErrNotFound", err)
	}
}

func TestHideRoomMessage(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "bob")
	roomID := env.seedRoom(t, owner)

	msg, _ := env.store.SaveRoomMessage(ctx, roomID, owner, "bad message", nil)

	other := env.seedRoom(t, owner)
	refused := auditTask()
	if err := env.store.HideRoomMessage(ctx, other, msg.ID, refused); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("hiding through another room: got %v, want ErrNotFound", err)
	}
	if messages, _, _ := env.store.GetRoomMessages(ctx, roomID, nil, 100); messages[0].Hidden {
		t.Fatal("message hidden through another room")
	}

	task := auditTask()
	if err := env.store.HideRoomMessage(ctx, roomID, msg.ID, task); err != nil {
		t.Fatalf("HideRoomMessage: %v", err)
	}

	messages, _, _ := env.store.GetRoomMessages(ctx, roomID, nil, 100)
	if !messages[0].Hidden {
		t.Error("expected message to be hidden")
	}

	// Only the committed hide left a task, under chat-service's producer.
	var ids []uuid.UUID
	rows, err := env.pool.Query(ctx, `SELECT event_id FROM task_outbox WHERE producer = 'chat-service'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) != 1 || ids[0] != task.EventID {
		t.Fatalf("expected only task %s in the outbox, got %v", task.EventID, ids)
	}
}

func auditTask() taskoutbox.Task {
	return taskoutbox.Task{EventID: uuid.New(), TaskType: "audit:record", Queue: "user", Payload: []byte(`{}`)}
}

func TestHideRoomMessageNotFound(t *testing.T) {
	env := newTestEnv(t)
	err := env.store.HideRoomMessage(context.Background(), uuid.New(), uuid.New(), auditTask())
	if err == nil {
		t.Error("expected error for non-existent message")
	}
}

func TestReportRoomMessage(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "carol")
	roomID := env.seedRoom(t, owner)
	msg, _ := env.store.SaveRoomMessage(ctx, roomID, owner, "offensive", nil)

	if err := env.store.ReportRoomMessage(ctx, roomID, msg.ID); err != nil {
		t.Fatalf("ReportRoomMessage: %v", err)
	}

	messages, _, _ := env.store.GetRoomMessages(ctx, roomID, nil, 100)
	if !messages[0].Reported {
		t.Error("expected message to be reported")
	}
}

func TestReportRoomMessage_OtherRoom(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "frank")
	roomID := env.seedRoom(t, owner)
	otherRoom := env.seedRoom(t, owner)
	msg, _ := env.store.SaveRoomMessage(ctx, roomID, owner, "offensive", nil)

	err := env.store.ReportRoomMessage(ctx, otherRoom, msg.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("ReportRoomMessage through another room: got %v, want ErrNotFound", err)
	}

	messages, _, _ := env.store.GetRoomMessages(ctx, roomID, nil, 100)
	if messages[0].Reported {
		t.Error("message reported through another room")
	}
}

// --- IsRoomParticipant -------------------------------------------------------

func TestIsRoomParticipant(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "dave")
	spectator := env.seedPlayer(t, "eve")
	roomID := env.seedRoom(t, owner)
	env.addPlayerToRoom(t, roomID, owner, 0)

	ok, err := env.store.IsRoomParticipant(ctx, roomID, owner)
	if err != nil {
		t.Fatalf("IsRoomParticipant: %v", err)
	}
	if !ok {
		t.Error("expected owner to be a participant")
	}

	ok, _ = env.store.IsRoomParticipant(ctx, roomID, spectator)
	if ok {
		t.Error("expected spectator to not be a participant")
	}
}

// --- Direct messages ---------------------------------------------------------

func TestSaveAndGetDMHistory(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	dm1, err := env.store.SaveDM(ctx, alice, bob, "hey bob", nil)
	if err != nil {
		t.Fatalf("SaveDM: %v", err)
	}
	if dm1.SenderID != alice || dm1.ReceiverID != bob {
		t.Error("sender/receiver mismatch")
	}

	dm2, _ := env.store.SaveDM(ctx, bob, alice, "hey alice", nil)

	history, err := env.store.GetDMHistory(ctx, alice, bob, nil, 50)
	if err != nil {
		t.Fatalf("GetDMHistory: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(history))
	}
	// Ordered by created_at ASC (chronological).
	if history[0].ID != dm1.ID || history[1].ID != dm2.ID {
		t.Error("expected messages in chronological order")
	}
}

func TestGetDMHistoryPagesNewestFirst(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")
	carol := env.seedPlayer(t, "carol")
	var ids []uuid.UUID
	for i := range 3 {
		dm, err := env.store.SaveDM(ctx, alice, bob, fmt.Sprintf("dm%d", i), nil)
		if err != nil {
			t.Fatalf("SaveDM: %v", err)
		}
		ids = append(ids, dm.ID)
	}
	elsewhere, _ := env.store.SaveDM(ctx, alice, carol, "other conversation", nil)

	newest, err := env.store.GetDMHistory(ctx, bob, alice, nil, 2)
	if err != nil {
		t.Fatalf("GetDMHistory: %v", err)
	}
	if len(newest) != 2 || newest[0].ID != ids[1] || newest[1].ID != ids[2] {
		t.Fatalf("newest page: got %v", newest)
	}
	older, err := env.store.GetDMHistory(ctx, alice, bob, &newest[0].ID, 2)
	if err != nil {
		t.Fatalf("GetDMHistory older: %v", err)
	}
	if len(older) != 1 || older[0].ID != ids[0] {
		t.Fatalf("older page: got %v", older)
	}
	if _, err := env.store.GetDMHistory(ctx, alice, bob, &elsewhere.ID, 2); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cursor from another conversation: got %v, want ErrNotFound", err)
	}
}

func TestGifMessagesRoundTrip(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")
	roomID := env.seedRoom(t, alice)
	g := &store.MessageGif{ID: "abc123", Title: "Dance", URL: "https://media1.giphy.com/media/abc123/200w.webp", StillURL: "https://media1.giphy.com/media/abc123/200w_s.gif", Width: 200, Height: 150}

	saved, err := env.store.SaveRoomMessage(ctx, roomID, alice, "", g)
	if err != nil {
		t.Fatalf("SaveRoomMessage: %v", err)
	}
	if saved.Gif == nil || *saved.Gif != *g {
		t.Fatalf("saved gif = %+v, want %+v", saved.Gif, g)
	}
	if _, err := env.store.SaveRoomMessage(ctx, roomID, alice, "text", nil); err != nil {
		t.Fatalf("SaveRoomMessage text: %v", err)
	}
	msgs, _, err := env.store.GetRoomMessages(ctx, roomID, nil, 50)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("GetRoomMessages = %d, %v", len(msgs), err)
	}
	if msgs[0].Gif == nil || *msgs[0].Gif != *g || msgs[1].Gif != nil {
		t.Fatalf("room gifs = %+v, %+v", msgs[0].Gif, msgs[1].Gif)
	}

	if _, err := env.store.SaveDM(ctx, alice, bob, "", g); err != nil {
		t.Fatalf("SaveDM: %v", err)
	}
	history, err := env.store.GetDMHistory(ctx, alice, bob, nil, 50)
	if err != nil || len(history) != 1 || history[0].Gif == nil || *history[0].Gif != *g {
		t.Fatalf("DM history = %+v, %v", history, err)
	}
	convos, err := env.store.ListDMConversations(ctx, bob)
	if err != nil || len(convos) != 1 || !convos[0].LastMessageGif || convos[0].LastMessage != "" {
		t.Fatalf("conversations = %+v, %v", convos, err)
	}
}

func TestMarkDMConversationRead(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")
	carol := env.seedPlayer(t, "carol")

	// More unread messages than a history page.
	for i := range 60 {
		if _, err := env.store.SaveDM(ctx, alice, bob, fmt.Sprintf("msg %d", i), nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := env.store.SaveDM(ctx, carol, bob, "from carol", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SaveDM(ctx, bob, alice, "reply", nil); err != nil {
		t.Fatal(err)
	}

	ids, err := env.store.MarkDMConversationRead(ctx, bob, alice)
	if err != nil {
		t.Fatalf("MarkDMConversationRead: %v", err)
	}
	if len(ids) != 60 {
		t.Errorf("marked %d messages, want 60", len(ids))
	}
	// Only carol's message is left unread for bob; alice still has bob's reply.
	if count, _ := env.store.GetUnreadDMCount(ctx, bob); count != 1 {
		t.Errorf("bob unread after marking: got %d, want 1", count)
	}
	if count, _ := env.store.GetUnreadDMCount(ctx, alice); count != 1 {
		t.Errorf("alice unread: got %d, want 1", count)
	}

	// A second call changes nothing.
	ids, err = env.store.MarkDMConversationRead(ctx, bob, alice)
	if err != nil || len(ids) != 0 {
		t.Errorf("second call: got %d ids, err %v; want none", len(ids), err)
	}
}

func TestMarkDMReadAndUnreadCount(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SaveDM(ctx, alice, bob, "msg 1", nil); err != nil {
		t.Fatal(err)
	}
	dm2, err := env.store.SaveDM(ctx, alice, bob, "msg 2", nil)
	if err != nil {
		t.Fatal(err)
	}

	count, err := env.store.GetUnreadDMCount(ctx, bob)
	if err != nil {
		t.Fatalf("GetUnreadDMCount: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 unread, got %d", count)
	}

	senderID, marked, err := env.store.MarkDMRead(ctx, dm2.ID, bob)
	if err != nil {
		t.Fatalf("MarkDMRead: %v", err)
	}
	if !marked {
		t.Fatal("expected marked=true for unread DM")
	}
	if senderID != alice {
		t.Errorf("expected sender %s, got %s", alice, senderID)
	}

	// Re-marking must be a no-op and report marked=false.
	if _, marked, err := env.store.MarkDMRead(ctx, dm2.ID, bob); err != nil || marked {
		t.Errorf("expected marked=false on already-read DM, got marked=%v err=%v", marked, err)
	}

	count, _ = env.store.GetUnreadDMCount(ctx, bob)
	if count != 1 {
		t.Errorf("expected 1 unread after marking one read, got %d", count)
	}
}

func TestListDMConversations(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")
	carol := env.seedPlayer(t, "carol")

	if _, err := env.store.SaveDM(ctx, alice, bob, "hi bob", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SaveDM(ctx, carol, alice, "hi alice", nil); err != nil {
		t.Fatal(err)
	}

	convos, err := env.store.ListDMConversations(ctx, alice)
	if err != nil {
		t.Fatalf("ListDMConversations: %v", err)
	}
	if len(convos) != 2 {
		t.Fatalf("expected 2 conversations, got %d", len(convos))
	}

	// Most recent first (carol→alice was last).
	if convos[0].OtherPlayerID != carol {
		t.Errorf("expected first conversation to be with carol")
	}
	if convos[0].OtherUsername != "carol" {
		t.Errorf("expected username carol, got %s", convos[0].OtherUsername)
	}
}

func TestListDMConversationsUnreadCount(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SaveDM(ctx, bob, alice, "msg 1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SaveDM(ctx, bob, alice, "msg 2", nil); err != nil {
		t.Fatal(err)
	}

	convos, _ := env.store.ListDMConversations(ctx, alice)
	if len(convos) != 1 {
		t.Fatalf("expected 1 conversation, got %d", len(convos))
	}
	if convos[0].UnreadCount != 2 {
		t.Errorf("expected 2 unread, got %d", convos[0].UnreadCount)
	}
}

func TestReportDM(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	dm, _ := env.store.SaveDM(ctx, alice, bob, "offensive dm", nil)

	if err := env.store.ReportDM(ctx, dm.ID, alice, bob); err != nil {
		t.Fatalf("ReportDM: %v", err)
	}

	history, _ := env.store.GetDMHistory(ctx, alice, bob, nil, 50)
	if !history[0].Reported {
		t.Error("expected DM to be reported")
	}
}

func TestReportDMNotFound(t *testing.T) {
	env := newTestEnv(t)
	err := env.store.ReportDM(context.Background(), uuid.New(), uuid.New(), uuid.New())
	if err == nil {
		t.Error("expected error for non-existent DM")
	}
}

// tryRecordDMRead runs RecordDMRead with a task carrying the record ID as
// its payload, and returns the record ID.
func tryRecordDMRead(env testEnv, actor uuid.UUID, conv string) (uuid.UUID, error) {
	var got uuid.UUID
	_, err := env.store.RecordDMRead(context.Background(), actor, conv, func(recordID uuid.UUID, _ time.Time) (taskoutbox.Task, error) {
		got = recordID
		task := auditTask()
		task.Payload = []byte(`{"event_id":"` + recordID.String() + `"}`)
		return task, nil
	})
	return got, err
}

func recordDMRead(t *testing.T, env testEnv, actor uuid.UUID, conv string) uuid.UUID {
	t.Helper()
	id, err := tryRecordDMRead(env, actor, conv)
	if err != nil {
		t.Fatalf("RecordDMRead: %v", err)
	}
	return id
}

func countOutbox(t *testing.T, env testEnv) int {
	t.Helper()
	var n int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM task_outbox WHERE producer = 'chat-service'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Pages of one owner access share a record ID until the window passes;
// each page still writes its own outbox task.
func TestRecordDMRead_Window(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	owner, otherOwner := uuid.New(), uuid.New()
	conv := uuid.NewString() + ":" + uuid.NewString()

	first := recordDMRead(t, env, owner, conv)
	if again := recordDMRead(t, env, owner, conv); again != first {
		t.Fatalf("second page: record %s, want %s", again, first)
	}
	if other := recordDMRead(t, env, owner, conv+"x"); other == first {
		t.Fatal("another conversation must get its own record")
	}
	if other := recordDMRead(t, env, otherOwner, conv); other == first {
		t.Fatal("another owner must get its own record")
	}
	if n := countOutbox(t, env); n != 4 {
		t.Fatalf("outbox rows: %d, want one per page (4)", n)
	}

	// Still inside the window just before it ends.
	if _, err := env.pool.Exec(ctx, `UPDATE dm_read_audit_windows SET started_at = NOW() - interval '9 minutes 50 seconds' WHERE actor_id = $1`, owner); err != nil {
		t.Fatal(err)
	}
	var startedBefore, startedAfter time.Time
	if err := env.pool.QueryRow(ctx, `SELECT started_at FROM dm_read_audit_windows WHERE actor_id = $1 AND conversation = $2`, owner, conv).Scan(&startedBefore); err != nil {
		t.Fatal(err)
	}
	if again := recordDMRead(t, env, owner, conv); again != first {
		t.Fatal("a page inside the window must keep the record")
	}
	// The window counts from the first page: a later page does not extend it.
	if err := env.pool.QueryRow(ctx, `SELECT started_at FROM dm_read_audit_windows WHERE actor_id = $1 AND conversation = $2`, owner, conv).Scan(&startedAfter); err != nil {
		t.Fatal(err)
	}
	if !startedAfter.Equal(startedBefore) {
		t.Fatalf("started_at moved from %v to %v on a later page", startedBefore, startedAfter)
	}
	// At 10 minutes from the first page the window is over.
	if _, err := env.pool.Exec(ctx, `UPDATE dm_read_audit_windows SET started_at = NOW() - interval '10 minutes' WHERE actor_id = $1`, owner); err != nil {
		t.Fatal(err)
	}
	next := recordDMRead(t, env, owner, conv)
	if next == first {
		t.Fatal("a page after the window must start a new record")
	}
	if again := recordDMRead(t, env, owner, conv); again != next {
		t.Fatal("the new window must then be reused")
	}
}

// The page time handed to newTask is the database clock, which every
// replica shares, not the replica's own.
func TestRecordDMRead_PageTimeFromDatabase(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	var at time.Time
	if _, err := env.store.RecordDMRead(ctx, uuid.New(), "a:b", func(_ uuid.UUID, pageAt time.Time) (taskoutbox.Task, error) {
		at = pageAt
		return auditTask(), nil
	}); err != nil {
		t.Fatal(err)
	}
	var started time.Time
	if err := env.pool.QueryRow(ctx, `SELECT started_at FROM dm_read_audit_windows`).Scan(&started); err != nil {
		t.Fatal(err)
	}
	if !at.Equal(started) {
		t.Fatalf("page time %v, want the window's database time %v", at, started)
	}
}

// A failed task build or insert leaves neither the task nor the window, so
// the read can fail closed and a retry starts clean.
func TestRecordDMRead_FailureRollsBack(t *testing.T) {
	env := newTestEnv(t)
	owner := uuid.New()
	conv := "a:b"
	_, err := env.store.RecordDMRead(context.Background(), owner, conv, func(uuid.UUID, time.Time) (taskoutbox.Task, error) {
		return taskoutbox.Task{}, errors.New("marshal failed")
	})
	if err == nil {
		t.Fatal("want an error")
	}
	var windows int
	if err := env.pool.QueryRow(context.Background(), `SELECT count(*) FROM dm_read_audit_windows`).Scan(&windows); err != nil {
		t.Fatal(err)
	}
	if windows != 0 || countOutbox(t, env) != 0 {
		t.Fatalf("after failure: %d windows, %d tasks, want none", windows, countOutbox(t, env))
	}
}

// Concurrent first pages (as from several replicas) agree on one record.
func TestRecordDMRead_ConcurrentFirstPages(t *testing.T) {
	env := newTestEnv(t)
	owner := uuid.New()
	conv := uuid.NewString() + ":" + uuid.NewString()
	const n = 12
	ids := make([]uuid.UUID, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { ids[i], errs[i] = tryRecordDMRead(env, owner, conv) })
	}
	wg.Wait()
	for i, id := range ids {
		if errs[i] != nil {
			t.Fatalf("page %d: %v", i+1, errs[i])
		}
		if id != ids[0] {
			t.Fatalf("page %d got record %s, page 1 got %s", i+1, id, ids[0])
		}
	}
	if got := countOutbox(t, env); got != n {
		t.Fatalf("outbox rows: %d, want %d", got, n)
	}
}
