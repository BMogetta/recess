package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/recess/services/ws-gateway/internal/hub"
	"github.com/recess/shared/middleware"
	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeBanClient answers user-service's CheckBan the way a test sets it up:
// banned, failing, or hanging until the caller's context ends.
type fakeBanClient struct {
	userv1.UserServiceClient
	banned bool
	err    error
	hang   bool

	mu       sync.Mutex
	calls    int
	playerID string
	ctxErr   error
	deadline time.Duration
}

func (f *fakeBanClient) CheckBan(ctx context.Context, in *userv1.CheckBanRequest, _ ...grpc.CallOption) (*userv1.CheckBanResponse, error) {
	f.mu.Lock()
	f.calls++
	f.playerID = in.GetPlayerId()
	if d, ok := ctx.Deadline(); ok {
		f.deadline = time.Until(d)
	}
	f.mu.Unlock()

	if f.hang {
		// A check without a deadline would hang the handshake forever;
		// give up well after the handler's own timeout instead.
		select {
		case <-ctx.Done():
		case <-time.After(15 * time.Second):
		}
		f.mu.Lock()
		f.ctxErr = ctx.Err()
		f.mu.Unlock()
		if ctx.Err() == nil {
			return nil, status.Error(codes.DeadlineExceeded, "check had no deadline")
		}
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	if f.err != nil {
		return nil, f.err
	}
	return &userv1.CheckBanResponse{IsBanned: f.banned}, nil
}

// banCall is what the fake saw of the handler's CheckBan calls.
type banCall struct {
	calls    int
	playerID string
	ctxErr   error
	deadline time.Duration
}

func (f *fakeBanClient) snapshot() banCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return banCall{calls: f.calls, playerID: f.playerID, ctxErr: f.ctxErr, deadline: f.deadline}
}

// banHandlers lists both upgrade handlers, each built with the user-service
// client under test and served the way the router would serve it.
var banHandlers = []struct {
	name  string
	serve func(h *hub.Hub, uc userv1.UserServiceClient) func(w http.ResponseWriter, r *http.Request)
}{
	{"RoomHandler", func(h *hub.Hub, uc userv1.UserServiceClient) func(http.ResponseWriter, *http.Request) {
		rh := RoomHandler(h, nil, allVisible{}, uc, &fakeGameClient{participant: true})
		roomID := uuid.NewString()
		return func(w http.ResponseWriter, r *http.Request) { rh(w, chiRouteContext(r, "roomID", roomID)) }
	}},
	{"PlayerHandler", func(h *hub.Hub, uc userv1.UserServiceClient) func(http.ResponseWriter, *http.Request) {
		return PlayerHandler(h, nil, allVisible{}, uc, &fakeGameClient{})
	}},
}

// banServer serves handler as playerID. With cancelRequest the request's
// context is already canceled when the handler runs, as when the browser
// drops the handshake during a fast re-render.
func banServer(t *testing.T, handler func(http.ResponseWriter, *http.Request), playerID uuid.UUID, cancelRequest bool) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := middleware.ContextWithPlayer(r.Context(), playerID, "p", "player")
		if cancelRequest {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}
		handler(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// expectRefused dials and checks the handshake answered want without
// opening a socket or taking a connection slot.
func expectRefused(t *testing.T, h *hub.Hub, wsURL string, playerID uuid.UUID, want int) {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		_ = conn.Close()
		t.Fatalf("socket upgraded, want a %d refusal", want)
	}
	if resp == nil {
		t.Fatalf("dial: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("status = %d, want %d", resp.StatusCode, want)
	}
	if n := h.PlayerSocketCount(playerID); n != 0 {
		t.Errorf("hub indexed %d sockets for the refused player", n)
	}
	if n := h.ConnCount(); n != 0 {
		t.Errorf("refused handshake holds %d connection slots", n)
	}
}

func expectCheckedOnce(t *testing.T, uc *fakeBanClient, playerID uuid.UUID) {
	t.Helper()
	got := uc.snapshot()
	if got.calls != 1 {
		t.Fatalf("CheckBan called %d times, want 1", got.calls)
	}
	if got.playerID != playerID.String() {
		t.Errorf("CheckBan player = %q, want %q", got.playerID, playerID)
	}
}

// The ban check is the only gate that keeps a banned player off real-time
// channels: a banned player gets 403 and no socket.
func TestUpgradeHandlers_BannedPlayerRefused(t *testing.T) {
	for _, tc := range banHandlers {
		t.Run(tc.name, func(t *testing.T) {
			h := hub.New(nil)
			uc := &fakeBanClient{banned: true}
			playerID := uuid.New()
			wsURL := banServer(t, tc.serve(h, uc), playerID, false)

			expectRefused(t, h, wsURL, playerID, http.StatusForbidden)
			expectCheckedOnce(t, uc, playerID)
		})
	}
}

func TestUpgradeHandlers_NotBannedPlayerUpgrades(t *testing.T) {
	for _, tc := range banHandlers {
		t.Run(tc.name, func(t *testing.T) {
			h := hub.New(nil)
			uc := &fakeBanClient{}
			playerID := uuid.New()
			wsURL := banServer(t, tc.serve(h, uc), playerID, false)

			conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			waitPlayerSockets(t, h, playerID, 1)
			expectCheckedOnce(t, uc, playerID)
		})
	}
}

// A ban status that cannot be read fails closed: 500, no socket.
func TestUpgradeHandlers_BanCheckErrorRefused(t *testing.T) {
	for _, tc := range banHandlers {
		t.Run(tc.name, func(t *testing.T) {
			h := hub.New(nil)
			uc := &fakeBanClient{err: status.Error(codes.Unavailable, "user-service down")}
			playerID := uuid.New()
			wsURL := banServer(t, tc.serve(h, uc), playerID, false)

			expectRefused(t, h, wsURL, playerID, http.StatusInternalServerError)
			expectCheckedOnce(t, uc, playerID)
		})
	}
}

// A check that never answers ends at the handler's own timeout, not at the
// request's cancellation (the check runs on a context detached from it), and
// fails closed: 500, no socket.
func TestUpgradeHandlers_BanCheckTimeoutRefused(t *testing.T) {
	for _, tc := range banHandlers {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := hub.New(nil)
			uc := &fakeBanClient{hang: true}
			playerID := uuid.New()
			wsURL := banServer(t, tc.serve(h, uc), playerID, true)

			expectRefused(t, h, wsURL, playerID, http.StatusInternalServerError)
			expectCheckedOnce(t, uc, playerID)
			got := uc.snapshot()
			if !errors.Is(got.ctxErr, context.DeadlineExceeded) {
				t.Errorf("check context ended with %v, want the handler's deadline", got.ctxErr)
			}
			if got.deadline <= 0 || got.deadline > 5*time.Second {
				t.Errorf("check deadline %v away, want within the handler's 5s", got.deadline)
			}
		})
	}
}
