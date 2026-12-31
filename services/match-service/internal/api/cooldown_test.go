package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	sharedmw "github.com/recess/shared/middleware"
)

func authed(req *http.Request, playerID uuid.UUID) *http.Request {
	return req.WithContext(sharedmw.ContextWithPlayer(req.Context(), playerID, "testuser", "player"))
}

// A no-show answers the join with 429, the reason and the time left, and
// the cooldown endpoint reports the same wait.
func TestQueueCooldown_NoShow(t *testing.T) {
	router, svc, _ := newTestRouterWithService(t)
	playerID := uuid.New()
	if _, err := svc.RecordNoShow(context.Background(), uuid.NewString(), playerID); err != nil {
		t.Fatalf("RecordNoShow: %v", err)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authed(httptest.NewRequest(http.MethodPost, "/api/v1/queue", nil), playerID))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("join: status %d, want 429: %s", rec.Code, rec.Body.String())
	}
	var join struct {
		Error          string `json:"error"`
		Reason         string `json:"reason"`
		RetryAfterSecs int    `json:"retry_after_secs"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &join)
	if join.Error != "queue cooldown active" || join.Reason != "no_show" || join.RetryAfterSecs != 120 {
		t.Errorf("join body = %+v", join)
	}
	if rec.Header().Get("Retry-After") != "120" {
		t.Errorf("Retry-After = %q, want 120", rec.Header().Get("Retry-After"))
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authed(httptest.NewRequest(http.MethodGet, "/api/v1/queue/cooldown", nil), playerID))
	if rec.Code != http.StatusOK {
		t.Fatalf("cooldown: status %d: %s", rec.Code, rec.Body.String())
	}
	var status struct {
		Reason         string `json:"reason"`
		RetryAfterSecs int    `json:"retry_after_secs"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &status)
	if status.Reason != "no_show" || status.RetryAfterSecs != 120 {
		t.Errorf("cooldown body = %+v", status)
	}
}

func TestQueueCooldown_None(t *testing.T) {
	router, _, _ := newTestRouterWithService(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authed(httptest.NewRequest(http.MethodGet, "/api/v1/queue/cooldown", nil), uuid.New()))
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"retry_after_secs\":0}\n" {
		t.Errorf("status %d body %q, want 200 with retry_after_secs 0 and no reason", rec.Code, rec.Body.String())
	}
}

func TestQueueCooldown_Unauthorized(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/queue/cooldown", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", rec.Code)
	}
}
