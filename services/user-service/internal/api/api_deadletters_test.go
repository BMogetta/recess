package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
	deadletterv1 "github.com/recess/shared/proto/deadletter/v1"
)

// fakeDeadLetters is an owner's deadletter.v1 service in memory.
type fakeDeadLetters struct {
	mu       sync.Mutex
	list     *deadletterv1.ListDeadLettersResponse
	listErr  error
	actErr   error
	replays  []string // "kind/source/id"
	discards []string
}

func (f *fakeDeadLetters) ListDeadLetters(context.Context, *deadletterv1.ListDeadLettersRequest, ...grpc.CallOption) (*deadletterv1.ListDeadLettersResponse, error) {
	return f.list, f.listErr
}

func (f *fakeDeadLetters) ReplayDeadLetter(_ context.Context, in *deadletterv1.ReplayDeadLetterRequest, _ ...grpc.CallOption) (*deadletterv1.ReplayDeadLetterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replays = append(f.replays, in.GetSource().GetKind().String()+"/"+in.GetSource().GetName()+"/"+in.GetId())
	return &deadletterv1.ReplayDeadLetterResponse{}, f.actErr
}

func (f *fakeDeadLetters) DiscardDeadLetter(_ context.Context, in *deadletterv1.DiscardDeadLetterRequest, _ ...grpc.CallOption) (*deadletterv1.DiscardDeadLetterResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discards = append(f.discards, in.GetSource().GetKind().String()+"/"+in.GetSource().GetName()+"/"+in.GetId())
	return &deadletterv1.DiscardDeadLetterResponse{}, f.actErr
}

var dlFailedAt = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func newDeadLetterRouter(st *mockStore) (http.Handler, *fakeDeadLetters, *fakeDeadLetters) {
	match := &fakeDeadLetters{list: &deadletterv1.ListDeadLettersResponse{
		Sources: []*deadletterv1.Source{
			{Kind: deadletterv1.Kind_KIND_STREAM, Name: "player.banned"},
			{Kind: deadletterv1.Kind_KIND_TASK, Name: "match"},
		},
		DeadLetters: []*deadletterv1.DeadLetter{{
			Source:         &deadletterv1.Source{Kind: deadletterv1.Kind_KIND_TASK, Name: "match"},
			Id:             "t1",
			Type:           "queue:match_expiry",
			Error:          "redis down",
			Attempts:       3,
			FailedAtUnixMs: dlFailedAt.UnixMilli(),
			Payload:        `{"match_id":"m"}`,
		}},
	}}
	down := &fakeDeadLetters{listErr: status.Error(codes.Unavailable, "connection refused")}
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := NewRouter(st, stubPublisher(), noopAuth, nil, nil, WithDeadLetterOwners(
		DeadLetterOwner{Service: "match-service", Client: match},
		DeadLetterOwner{Service: "auth-service", Client: down},
	))
	return router, match, down
}

func getAs(t *testing.T, h http.Handler, path string, playerID uuid.UUID, role string) *httptest.ResponseRecorder {
	t.Helper()
	req := withAuth(httptest.NewRequest(http.MethodGet, path, nil), playerID, role)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestListDeadLetters_EveryOwnerAndUnavailableOnes(t *testing.T) {
	st := newMockStore()
	router, _, _ := newDeadLetterRouter(st)
	manager := st.addPlayer(store.RoleManager)

	rec := getAs(t, router, "/api/v1/admin/dead-letters", manager, sharedmw.RoleManager)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Services []deadLetterService `json:"services"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Services) != 2 || body.Services[0].Service != "match-service" || body.Services[1].Service != "auth-service" {
		t.Fatalf("services not in owner order: %+v", body.Services)
	}
	m := body.Services[0]
	if !m.Available || len(m.Sources) != 2 || m.Sources[0] != (deadLetterSource{Kind: "stream", Name: "player.banned"}) {
		t.Fatalf("match-service: %+v", m)
	}
	if len(m.DeadLetters) != 1 {
		t.Fatalf("dead letters: %+v", m.DeadLetters)
	}
	dl := m.DeadLetters[0]
	if dl.Kind != "task" || dl.Source != "match" || dl.ID != "t1" || dl.Type != "queue:match_expiry" ||
		dl.Error != "redis down" || dl.Attempts != 3 || dl.Payload != `{"match_id":"m"}` ||
		dl.FailedAt == nil || !dl.FailedAt.Equal(dlFailedAt) {
		t.Fatalf("dead letter: %+v", dl)
	}
	if a := body.Services[1]; a.Available || len(a.Sources) != 0 || len(a.DeadLetters) != 0 {
		t.Fatalf("a failing owner must be listed as unavailable, got %+v", a)
	}
	// Arrays, never null: the frontend schema requires them.
	if strings.Contains(rec.Body.String(), "null") {
		t.Fatalf("body has a null: %s", rec.Body.String())
	}
}

func dlAction(kind, source, id string) map[string]any {
	return map[string]any{"service": "match-service", "kind": kind, "source": source, "id": id}
}

func TestReplayDeadLetter_CallsOwnerAndAudits(t *testing.T) {
	st := newMockStore()
	router, match, _ := newDeadLetterRouter(st)
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/dead-letters/replay", manager, sharedmw.RoleManager, dlAction("task", "match", "t1"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if len(match.replays) != 1 || match.replays[0] != "KIND_TASK/match/t1" {
		t.Fatalf("owner got %v", match.replays)
	}
	if len(st.auditLogs) != 1 {
		t.Fatalf("want 1 audit row, got %d", len(st.auditLogs))
	}
	a := st.auditLogs[0]
	if a.ActorID != manager || a.Action != "dead_letter_replayed" || a.TargetType != "dead_letter" ||
		a.TargetID != "match-service/task/match/t1" || !strings.Contains(string(a.Details), `"outcome":"ok"`) {
		t.Fatalf("audit row: %+v %s", a, a.Details)
	}
}

func TestReplayDeadLetter_HandlerFailsAgain(t *testing.T) {
	st := newMockStore()
	router, match, _ := newDeadLetterRouter(st)
	match.actErr = status.Error(codes.FailedPrecondition, "replay 1-0: db down")
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/dead-letters/replay", manager, sharedmw.RoleManager, dlAction("stream", "player.banned", "1-0"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "db down") {
		t.Fatalf("the owner's error leaked into the response: %s", rec.Body.String())
	}
	if len(st.auditLogs) != 1 || !strings.Contains(string(st.auditLogs[0].Details), `"outcome":"failed"`) ||
		!strings.Contains(string(st.auditLogs[0].Details), "db down") {
		t.Fatalf("a failed replay must be audited with its error: %+v", st.auditLogs)
	}
}

func TestDiscardDeadLetter_CallsOwnerAndAudits(t *testing.T) {
	st := newMockStore()
	router, match, _ := newDeadLetterRouter(st)
	manager := st.addPlayer(store.RoleManager)

	rec := postJSONAs(t, router, "/api/v1/admin/dead-letters/discard", manager, sharedmw.RoleManager, dlAction("stream", "player.banned", "1-0"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if len(match.discards) != 1 || match.discards[0] != "KIND_STREAM/player.banned/1-0" || len(match.replays) != 0 {
		t.Fatalf("owner got discards %v replays %v", match.discards, match.replays)
	}
	if len(st.auditLogs) != 1 || st.auditLogs[0].Action != "dead_letter_discarded" {
		t.Fatalf("audit: %+v", st.auditLogs)
	}
}

func TestDeadLetterAction_OwnerErrors(t *testing.T) {
	for _, tc := range []struct {
		err     error
		code    int
		outcome string
	}{
		{status.Error(codes.NotFound, "dead letter not found"), http.StatusNotFound, "not_found"},
		{status.Error(codes.DataLoss, "replayed but not deleted"), http.StatusConflict, "replayed_not_deleted"},
		{status.Error(codes.InvalidArgument, "unknown source"), http.StatusBadRequest, "invalid"},
		{status.Error(codes.Unavailable, "connection refused"), http.StatusBadGateway, "unavailable"},
		{errors.New("plain"), http.StatusBadGateway, "unavailable"},
	} {
		st := newMockStore()
		router, match, _ := newDeadLetterRouter(st)
		match.actErr = tc.err
		manager := st.addPlayer(store.RoleManager)
		rec := postJSONAs(t, router, "/api/v1/admin/dead-letters/discard", manager, sharedmw.RoleManager, dlAction("task", "match", "t1"))
		if rec.Code != tc.code {
			t.Errorf("%v: got %d, want %d", tc.err, rec.Code, tc.code)
		}
		if len(st.auditLogs) != 1 || !strings.Contains(string(st.auditLogs[0].Details), `"outcome":"`+tc.outcome+`"`) {
			t.Errorf("%v: audit %+v", tc.err, st.auditLogs)
		}
	}
}

func TestDeadLetterAction_RejectsBadRequestsWithoutCallingOwners(t *testing.T) {
	st := newMockStore()
	router, match, down := newDeadLetterRouter(st)
	manager := st.addPlayer(store.RoleManager)
	for name, body := range map[string]map[string]any{
		"unknown service": {"service": "chat-service", "kind": "task", "source": "match", "id": "t1"},
		"bad kind":        {"service": "match-service", "kind": "queue", "source": "match", "id": "t1"},
		"no id":           {"service": "match-service", "kind": "task", "source": "match"},
		"no source":       {"service": "match-service", "kind": "task", "id": "t1"},
	} {
		rec := postJSONAs(t, router, "/api/v1/admin/dead-letters/replay", manager, sharedmw.RoleManager, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}
	if len(match.replays)+len(down.replays) != 0 || len(st.auditLogs) != 0 {
		t.Fatalf("a rejected request reached an owner or the audit log: %v %v", match.replays, st.auditLogs)
	}
}

func TestDeadLetters_NonAdminsGet403(t *testing.T) {
	st := newMockStore()
	router, match, _ := newDeadLetterRouter(st)
	player := st.addPlayer(store.RolePlayer)

	if rec := getAs(t, router, "/api/v1/admin/dead-letters", player, sharedmw.RolePlayer); rec.Code != http.StatusForbidden {
		t.Fatalf("list: got %d", rec.Code)
	}
	for _, path := range []string{"/api/v1/admin/dead-letters/replay", "/api/v1/admin/dead-letters/discard"} {
		if rec := postJSONAs(t, router, path, player, sharedmw.RolePlayer, dlAction("task", "match", "t1")); rec.Code != http.StatusForbidden {
			t.Fatalf("%s: got %d", path, rec.Code)
		}
	}
	if len(match.replays)+len(match.discards) != 0 || len(st.auditLogs) != 0 {
		t.Fatal("a refused caller reached an owner")
	}
}
