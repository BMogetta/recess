package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	sharedmw "github.com/recess/shared/middleware"
)

// A DM retried with the same Idempotency-Key is stored once and the retry
// gets the first response.
func TestSendDM_IdempotencyKey(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	st := newMockStore()
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, NewPublisher(rdb), noopAuth, nil, "chat-service-test", newMockUserChecker(), nil, nil, nil, nil)
	sender, receiver := uuid.New(), uuid.New()

	send := func(key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/players/"+receiver.String()+"/dm", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(sharedmw.IdempotencyHeader, key)
		req = withAuth(req, sender, sharedmw.RolePlayer)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	first := send("dm-1", `{"content":"hey"}`)
	retry := send("dm-1", `{"content":"hey"}`)
	if first.Code != http.StatusCreated || retry.Code != http.StatusCreated || retry.Body.String() != first.Body.String() {
		t.Fatalf("got %d then %d (%s), want the first 201 replayed", first.Code, retry.Code, retry.Body.String())
	}
	if len(st.directMsgs) != 1 {
		t.Fatalf("expected 1 DM stored, got %d", len(st.directMsgs))
	}
	if rec := send("dm-1", `{"content":"other"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("same key, other body: got %d, want 422", rec.Code)
	}
	if rec := send("dm-2", `{"content":"hey"}`); rec.Code != http.StatusCreated || len(st.directMsgs) != 2 {
		t.Fatalf("new key: got %d with %d DMs, want a second DM", rec.Code, len(st.directMsgs))
	}
}
