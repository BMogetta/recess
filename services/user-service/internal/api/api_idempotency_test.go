package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	sharedmw "github.com/recess/shared/middleware"
)

// A friend request retried with the same Idempotency-Key runs once and the
// retry gets the first response, even though a second run would now answer
// 409 (request already pending).
func TestSendFriendRequest_IdempotencyKey(t *testing.T) {
	st := newMockStore()
	pub, _, _ := newTestPublisher(t)
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, pub, noopAuth, nil, nil)
	requester, target := uuid.New(), uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, target)

	send := func(key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(""))
		req.Header.Set(sharedmw.IdempotencyHeader, key)
		req = withAuth(req, requester, sharedmw.RolePlayer)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	first := send("fr-1")
	retry := send("fr-1")
	if first.Code != http.StatusCreated || retry.Code != http.StatusCreated || retry.Body.String() != first.Body.String() {
		t.Fatalf("got %d then %d (%s), want the first 201 replayed", first.Code, retry.Code, retry.Body.String())
	}
	if retry.Header().Get(sharedmw.IdempotencyReplayedHeader) != "true" {
		t.Fatal("the retry must be a replay")
	}
	// Another caller with the same key is not answered from the store.
	other := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/players/%s/friends/%s", target, uuid.New()), nil)
	other.Header.Set(sharedmw.IdempotencyHeader, "fr-1")
	other = withAuth(other, target, sharedmw.RolePlayer)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, other)
	if rec.Header().Get(sharedmw.IdempotencyReplayedHeader) != "" {
		t.Fatal("a key is scoped to its caller")
	}
}
