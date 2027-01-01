package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/testutil"
)

// Every match-service response with a schema is validated against it, from
// the real handlers, in each queue state a client can see.
func TestResponses_MatchSchemas(t *testing.T) {
	router, svc, _ := newTestRouterWithService(t)
	ctx := context.Background()
	call := func(method, path string, playerID uuid.UUID) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, authed(httptest.NewRequest(method, path, nil), playerID))
		return rec
	}

	idle, queued := uuid.New(), uuid.New()
	testutil.CheckResponseSchema(t, "get_queue_status.response", call(http.MethodGet, "/api/v1/queue/status", idle))
	testutil.CheckResponseSchema(t, "get_queue_cooldown.response", call(http.MethodGet, "/api/v1/queue/cooldown", idle))

	testutil.CheckResponseSchema(t, "join_queue.response", call(http.MethodPost, "/api/v1/queue", queued))
	testutil.CheckResponseSchema(t, "get_queue_status.response", call(http.MethodGet, "/api/v1/queue/status", queued))

	// A second player makes a pair: both see the proposal.
	testutil.CheckResponseSchema(t, "join_queue.response", call(http.MethodPost, "/api/v1/queue", uuid.New()))
	svc.FindAndPropose(ctx)
	found := call(http.MethodGet, "/api/v1/queue/status", queued)
	if !strings.Contains(found.Body.String(), `"match_found"`) {
		t.Fatalf("want a proposal, got %s", found.Body.String())
	}
	testutil.CheckResponseSchema(t, "get_queue_status.response", found)

	noShow := uuid.New()
	if _, err := svc.RecordNoShow(ctx, uuid.NewString(), noShow); err != nil {
		t.Fatalf("RecordNoShow: %v", err)
	}
	testutil.CheckResponseSchema(t, "get_queue_cooldown.response", call(http.MethodGet, "/api/v1/queue/cooldown", noShow))
}
