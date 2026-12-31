package api

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/redis/go-redis/v9"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")

func feedbackPath(id uuid.UUID) string { return fmt.Sprintf("/api/v1/players/%s/feedback", id) }

func feedbackBody(extra map[string]any) map[string]any {
	b := map[string]any{
		"category":    "bug",
		"description": "the board does not redraw after a reconnect",
		"app_version": "1.4.0",
		"route":       "/game/$sessionId",
	}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func screenshot(contentType string, data []byte) map[string]any {
	return map[string]any{"content_type": contentType, "data": base64.StdEncoding.EncodeToString(data)}
}

func newLimitedRouter(t *testing.T, st *mockStore, limiter *sharedmw.ActorLimiter) http.Handler {
	t.Helper()
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	return NewRouter(st, stubPublisher(), noopAuth, schemas, limiter)
}

func TestCreateFeedback_StoresForCaller(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	player := uuid.New()

	rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer,
		feedbackBody(map[string]any{"screenshot": screenshot("image/png", pngBytes)}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	fb := decodeResponse[store.Feedback](t, rec)
	if fb.PlayerID != player || !fb.HasScreenshot || fb.Status != store.FeedbackStatusNew {
		t.Fatalf("unexpected entry: %+v", fb)
	}
	if strings.Contains(rec.Body.String(), "data") {
		t.Fatalf("response must not echo the screenshot: %s", rec.Body.String())
	}
}

// Feedback is always filed as the caller: posting under another player's id
// is refused and stores nothing.
func TestCreateFeedback_OtherPlayersPathForbidden(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	caller, victim := uuid.New(), uuid.New()

	rec := postJSONAs(t, router, feedbackPath(victim), caller, sharedmw.RolePlayer, feedbackBody(nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.feedback) != 0 {
		t.Fatalf("nothing should be stored, got %d entries", len(st.feedback))
	}
}

func TestCreateFeedback_RejectsInvalidInput(t *testing.T) {
	big := append(append([]byte{}, pngBytes...), make([]byte, maxFeedbackScreenshot)...)
	cases := map[string]map[string]any{
		"unknown category":       {"category": "rant"},
		"empty description":      {"description": ""},
		"description too long":   {"description": strings.Repeat("a", maxFeedbackDescription+1)},
		"concrete path as route": {"route": "/profile/0b7e9c1a-5d2f-4c3e-9a1b-2f3e4d5c6b7a"},
		"query in route":         {"route": "/profile/$playerId?x=<script>"},
		"bad app version":        {"app_version": "1.0 beta"},
		"gif screenshot":         {"screenshot": screenshot("image/gif", []byte("GIF89a......"))},
		"type mismatch":          {"screenshot": screenshot("image/jpeg", pngBytes)},
		"html labelled png":      {"screenshot": screenshot("image/png", []byte("<html><script>alert(1)</script>"))},
		"not base64":             {"screenshot": map[string]any{"content_type": "image/png", "data": "%%%%"}},
		"oversized screenshot":   {"screenshot": screenshot("image/png", big)},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			st := newMockStore()
			router := newTestRouter(st)
			player := uuid.New()
			rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer, feedbackBody(extra))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if len(st.feedback) != 0 {
				t.Fatal("nothing should be stored")
			}
		})
	}
}

// The schema refuses fields it does not define, so a body cannot smuggle a
// player_id or a status.
func TestCreateFeedback_SchemaRejectsExtraFields(t *testing.T) {
	st := newMockStore()
	router := newLimitedRouter(t, st, nil)
	player := uuid.New()

	for _, extra := range []map[string]any{{"player_id": uuid.New().String()}, {"status": "closed"}} {
		rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer, feedbackBody(extra))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%v: expected 400, got %d: %s", extra, rec.Code, rec.Body.String())
		}
	}
	rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer, feedbackBody(nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid body: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateFeedback_RateLimitedPerPlayer(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	st := newMockStore()
	router := newLimitedRouter(t, st, sharedmw.NewActorLimiter(rdb, "user-service"))
	player, other := uuid.New(), uuid.New()

	for i := range feedbackRateLimit.Limit {
		rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer, feedbackBody(nil))
		if rec.Code != http.StatusCreated {
			t.Fatalf("request %d: expected 201, got %d: %s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer, feedbackBody(nil))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over the limit: expected 429, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "feedback_rate_limited") {
		t.Fatalf("expected feedback_rate_limited, got %s", rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected a Retry-After header")
	}
	// Another player's budget is separate.
	rec = postJSONAs(t, router, feedbackPath(other), other, sharedmw.RolePlayer, feedbackBody(nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("other player: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
}

// Only the feedback route accepts a body large enough for a screenshot.
func TestBodyLimit_LargeOnlyForFeedback(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	player := uuid.New()

	// A screenshot near the limit fits the feedback route.
	shot := append(append([]byte{}, pngBytes...), make([]byte, maxFeedbackScreenshot-len(pngBytes))...)
	rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer,
		feedbackBody(map[string]any{"screenshot": screenshot("image/png", shot)}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("feedback with a 1 MiB screenshot: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Past the feedback limit the body is cut off before decoding.
	pad := strings.Repeat(" ", feedbackBodyLimit)
	over := `{"category":"bug","description":"x","app_version":"1","route":"/"` + pad + `}`
	if code := postRaw(router, feedbackPath(player), player, over); code != http.StatusBadRequest {
		t.Fatalf("feedback body over the limit: expected 400, got %d", code)
	}

	// Other routes keep the default limit. Whitespace padding keeps the JSON
	// valid, so only the body limit can refuse it: the mute handler has no
	// length check of its own.
	muted := uuid.NewString()
	small := `{"muted_id":"` + muted + `"}`
	mutePath := fmt.Sprintf("/api/v1/players/%s/mute", player)
	padded := `{"muted_id":"` + muted + `"` + strings.Repeat(" ", defaultBodyLimit) + `}`
	if code := postRaw(router, mutePath, player, padded); code != http.StatusBadRequest {
		t.Fatalf("mute body over the default limit: expected 400, got %d", code)
	}
	if code := postRaw(router, mutePath, player, small); code >= 300 {
		t.Fatalf("small mute body: expected success, got %d", code)
	}
}

func postRaw(router http.Handler, path string, player uuid.UUID, body string) int {
	req := withAuth(httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body)), player, sharedmw.RolePlayer)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr.Code
}

func TestAdminFeedback_RequiresManager(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	player := st.addPlayer(store.RolePlayer)
	fb, _ := st.CreateFeedback(t.Context(), store.CreateFeedbackParams{
		PlayerID: player, Category: "bug", Description: "x", AppVersion: "1", Route: "/",
		Screenshot: pngBytes, ScreenshotType: "image/png",
	})

	paths := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/feedback"},
		{http.MethodGet, "/api/v1/admin/feedback/" + fb.ID.String() + "/screenshot"},
		{http.MethodPut, "/api/v1/admin/feedback/" + fb.ID.String() + "/status"},
	}
	for _, p := range paths {
		var rec *httptest.ResponseRecorder
		if p.method == http.MethodPut {
			rec = putJSONAs(t, router, p.path, player, sharedmw.RolePlayer, map[string]any{"status": "closed"})
		} else {
			rec = getJSONAs(t, router, p.path, player, sharedmw.RolePlayer)
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as player: expected 403, got %d", p.method, p.path, rec.Code)
		}
	}
	if st.feedback[0].entry.Status != store.FeedbackStatusNew {
		t.Fatal("a player must not change the status")
	}
}

func TestAdminFeedback_ListFilterAndStatus(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)
	sender := uuid.New()
	a, _ := st.CreateFeedback(t.Context(), store.CreateFeedbackParams{PlayerID: sender, Category: "bug", Description: "a", AppVersion: "1", Route: "/"})
	b, _ := st.CreateFeedback(t.Context(), store.CreateFeedbackParams{PlayerID: sender, Category: "other", Description: "b", AppVersion: "1", Route: "/"})

	rec := getJSONAs(t, router, "/api/v1/admin/feedback", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if items := decodeResponse[[]store.Feedback](t, rec); len(items) != 2 || items[0].ID != b.ID {
		t.Fatalf("list: want both, newest first, got %+v", items)
	}

	rec = putJSONAs(t, router, "/api/v1/admin/feedback/"+a.ID.String()+"/status", manager, sharedmw.RoleManager, map[string]any{"status": "seen"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = getJSONAs(t, router, "/api/v1/admin/feedback?status=seen", manager, sharedmw.RoleManager)
	if items := decodeResponse[[]store.Feedback](t, rec); len(items) != 1 || items[0].ID != a.ID {
		t.Fatalf("filter seen: got %+v", items)
	}
	if n := len(st.auditLogs); n != 1 || st.auditLogs[0].Action != "feedback_status_changed" {
		t.Fatalf("expected one feedback_status_changed audit row, got %+v", st.auditLogs)
	}

	for _, bad := range []string{"?status=pending", "?status=new'--"} {
		rec = getJSONAs(t, router, "/api/v1/admin/feedback"+bad, manager, sharedmw.RoleManager)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("filter %q: expected 400, got %d", bad, rec.Code)
		}
	}
	rec = putJSONAs(t, router, "/api/v1/admin/feedback/"+a.ID.String()+"/status", manager, sharedmw.RoleManager, map[string]any{"status": "deleted"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad status: expected 400, got %d", rec.Code)
	}
	rec = putJSONAs(t, router, "/api/v1/admin/feedback/"+uuid.NewString()+"/status", manager, sharedmw.RoleManager, map[string]any{"status": "seen"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing entry: expected 404, got %d", rec.Code)
	}
}

func TestAdminFeedback_ScreenshotHeaders(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	manager := st.addPlayer(store.RoleManager)
	withShot, _ := st.CreateFeedback(t.Context(), store.CreateFeedbackParams{
		PlayerID: uuid.New(), Category: "bug", Description: "x", AppVersion: "1", Route: "/",
		Screenshot: pngBytes, ScreenshotType: "image/png",
	})
	without, _ := st.CreateFeedback(t.Context(), store.CreateFeedbackParams{
		PlayerID: uuid.New(), Category: "bug", Description: "y", AppVersion: "1", Route: "/",
	})

	rec := getJSONAs(t, router, "/api/v1/admin/feedback/"+withShot.ID.String()+"/screenshot", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
		t.Fatalf("screenshot: got %d", rec.Code)
	}
	for header, want := range map[string]string{
		"Content-Type":            "image/png",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox",
		"Cache-Control":           "private, no-store",
		"Content-Disposition":     "inline",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	rec = getJSONAs(t, router, "/api/v1/admin/feedback/"+without.ID.String()+"/screenshot", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("no screenshot: expected 404, got %d", rec.Code)
	}
}
