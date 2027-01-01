package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

// --- settings ----------------------------------------------------------------

func TestUpsertPlayerSettings_RefusesOutOfRangeValues(t *testing.T) {
	player := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/settings", player)
	bodies := []map[string]any{
		{"theme": "dark"},
		{"language": "fr"},
		{"font_size": "huge"},
		{"allow_dms": "everyone"},
		{"volume_master": 1.5},
		{"volume_music": -1},
	}
	routers := map[string]http.Handler{
		"handler": newTestRouter(newMockStore()),
		"schema":  newSchemaRouter(t, newMockStore()),
	}
	for name, router := range routers {
		for _, body := range bodies {
			rec := putJSONAs(t, router, path, player, sharedmw.RolePlayer, body)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s %v: got %d, want 400", name, body, rec.Code)
			}
		}
	}

	// The handler's message names no key or value.
	rec := putJSONAs(t, routers["handler"], path, player, sharedmw.RolePlayer, map[string]any{"allow_dms": "everyone"})
	if strings.Contains(rec.Body.String(), "allow_dms") || strings.Contains(rec.Body.String(), "everyone") {
		t.Fatalf("400 echoes the input: %s", rec.Body.String())
	}

	ok := map[string]any{"theme": "slate", "language": "es", "font_size": "small", "allow_dms": "nobody", "volume_master": 0, "volume_sfx": 1}
	for name, router := range routers {
		if rec := putJSONAs(t, router, path, player, sharedmw.RolePlayer, ok); rec.Code != http.StatusOK {
			t.Errorf("%s: valid settings got %d: %s", name, rec.Code, rec.Body.String())
		}
	}
}

// --- reports -----------------------------------------------------------------

func reportPath(id uuid.UUID) string { return fmt.Sprintf("/api/v1/players/%s/report", id) }

func TestCreateReport_TrimsAndRequiresReason(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	reporter, reported := uuid.New(), uuid.New()

	rec := postJSONAs(t, router, reportPath(reporter), reporter, sharedmw.RolePlayer, map[string]any{
		"reported_id": reported.String(), "reason": " \n\t ",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blank reason: got %d, want 400", rec.Code)
	}

	rec = postJSONAs(t, router, reportPath(reporter), reporter, sharedmw.RolePlayer, map[string]any{
		"reported_id": reported.String(), "reason": "  spam  ",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	reports, _ := st.ListPendingReports(context.Background(), 50, 0)
	if len(reports) != 1 || reports[0].Reason != "spam" {
		t.Fatalf("stored reports: %+v", reports)
	}
}

func TestCreateReport_BoundsContext(t *testing.T) {
	reporter, reported := uuid.New(), uuid.New()
	tooMany := map[string]any{}
	for i := range maxReportContextKeys + 1 {
		tooMany[fmt.Sprintf("k%d", i)] = i
	}
	bad := []any{
		"a string",
		[]any{1, 2},
		map[string]any{"nested": map[string]any{"a": 1}},
		map[string]any{"list": []any{1}},
		map[string]any{"long": strings.Repeat("x", maxReportContextValue+1)},
		map[string]any{strings.Repeat("k", maxReportContextKey+1): 1},
		tooMany,
	}
	routers := map[string]http.Handler{
		"handler": newTestRouter(newMockStore()),
		"schema":  newSchemaRouter(t, newMockStore()),
	}
	for name, router := range routers {
		for _, ctx := range bad {
			rec := postJSONAs(t, router, reportPath(reporter), reporter, sharedmw.RolePlayer, map[string]any{
				"reported_id": reported.String(), "reason": "spam", "context": ctx,
			})
			if rec.Code != http.StatusBadRequest {
				raw, _ := json.Marshal(ctx)
				t.Errorf("%s context %.60s: got %d, want 400", name, raw, rec.Code)
			}
		}
		for _, ctx := range []any{nil, map[string]any{"room_id": uuid.NewString(), "move": 3, "ranked": true}} {
			rec := postJSONAs(t, router, reportPath(reporter), reporter, sharedmw.RolePlayer, map[string]any{
				"reported_id": reported.String(), "reason": "spam", "context": ctx,
			})
			if rec.Code != http.StatusCreated {
				t.Errorf("%s context %v: got %d: %s", name, ctx, rec.Code, rec.Body.String())
			}
		}
	}

	// Over the byte cap even with few keys (handler check).
	big := map[string]any{}
	for i := range maxReportContextKeys {
		big[fmt.Sprintf("key_%02d", i)] = strings.Repeat("y", maxReportContextValue)
	}
	rec := postJSONAs(t, routers["handler"], reportPath(reporter), reporter, sharedmw.RolePlayer, map[string]any{
		"reported_id": reported.String(), "reason": "spam", "context": big,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized context: got %d, want 400", rec.Code)
	}
}

func TestCreateReport_UnknownPlayerIs404(t *testing.T) {
	st := newMockStore()
	st.reportErr = store.ErrNotFound
	router := newTestRouter(st)
	reporter := uuid.New()

	rec := postJSONAs(t, router, reportPath(reporter), reporter, sharedmw.RolePlayer, map[string]any{
		"reported_id": uuid.NewString(), "reason": "spam",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404: %s", rec.Code, rec.Body.String())
	}
}

// --- feedback ----------------------------------------------------------------

func TestCreateFeedback_RefusesBlankDescription(t *testing.T) {
	player := uuid.New()
	routers := map[string]http.Handler{
		"handler": newTestRouter(newMockStore()),
		"schema":  newSchemaRouter(t, newMockStore()),
	}
	for name, router := range routers {
		rec := postJSONAs(t, router, feedbackPath(player), player, sharedmw.RolePlayer,
			feedbackBody(map[string]any{"description": " \n\t "}))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, rec.Code)
		}
	}

	st := newMockStore()
	rec := postJSONAs(t, newTestRouter(st), feedbackPath(player), player, sharedmw.RolePlayer,
		feedbackBody(map[string]any{"description": "  it froze  "}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if fb := decodeResponse[store.Feedback](t, rec); fb.Description != "it froze" {
		t.Fatalf("description = %q, want it trimmed", fb.Description)
	}
}
