package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func getStatus(t *testing.T, router http.Handler, playerID uuid.UUID) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authed(httptest.NewRequest(http.MethodGet, "/api/v1/queue/status", nil), playerID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return body
}

func TestQueueStatus_Idle(t *testing.T) {
	router, _, _ := newTestRouterWithService(t)
	body := getStatus(t, router, uuid.New())
	if len(body) != 1 || body["status"] != "idle" {
		t.Errorf("body = %v, want only status idle", body)
	}
}

// The endpoint answers for the caller only: another player's queue entry
// does not show up.
func TestQueueStatus_CallerOnly(t *testing.T) {
	router, svc, _ := newTestRouterWithService(t)
	queued := uuid.New()
	if _, err := svc.Enqueue(context.Background(), queued); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	body := getStatus(t, router, queued)
	if body["status"] != "queued" || body["joined_at"] == nil {
		t.Errorf("queued player: body = %v, want queued with joined_at", body)
	}
	if other := getStatus(t, router, uuid.New()); other["status"] != "idle" {
		t.Errorf("other player: body = %v, want idle", other)
	}
}

func TestQueueStatus_Unauthorized(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/queue/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", rec.Code)
	}
}

func TestQueueStatus_RedisError(t *testing.T) {
	router, _, mr := newTestRouterWithService(t)
	mr.Close()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authed(httptest.NewRequest(http.MethodGet, "/api/v1/queue/status", nil), uuid.New()))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", rec.Code)
	}
}
