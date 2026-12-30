package handler

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/recess/services/ws-gateway/internal/hub"
	"github.com/recess/services/ws-gateway/internal/presence"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
	sharedws "github.com/recess/shared/ws"
)

// sessionServer serves PlayerHandler with the player, family and token
// expiry the auth middleware would put in the context. Each request reads
// its family and expiry from the X-Test-Sid and X-Test-Exp headers.
func sessionServer(t *testing.T, h *hub.Hub, playerID uuid.UUID) string {
	t.Helper()
	rdb, _ := testutil.NewTestRedis(t)
	handler := PlayerHandler(h, presence.New(rdb), allVisible{}, nil, &fakeGameClient{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		exp, err := time.Parse(time.RFC3339Nano, r.Header.Get("X-Test-Exp"))
		if err != nil {
			exp = time.Now().Add(time.Hour)
		}
		ctx := middleware.ContextWithPlayer(r.Context(), playerID, "p", "player")
		ctx = middleware.ContextWithSession(ctx, r.Header.Get("X-Test-Sid"), exp)
		handler(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dialSession(t *testing.T, wsURL, sid string, exp time.Time) *websocket.Conn {
	t.Helper()
	hdr := http.Header{}
	hdr.Set("X-Test-Sid", sid)
	hdr.Set("X-Test-Exp", exp.Format(time.RFC3339Nano))
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// readCloseCode reads until the server closes the socket and returns the
// close code, or -1 when nothing closes it within wait.
func readCloseCode(t *testing.T, conn *websocket.Conn, wait time.Duration) int {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(wait))
	for {
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		var ce *websocket.CloseError
		if errors.As(err, &ce) {
			return ce.Code
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return -1
		}
		t.Fatalf("read: %v", err)
	}
}

// A socket must not outlive its access token: at exp it closes with 4001 so
// the client refreshes and reconnects (the handshake then checks the new
// token, denylist included).
func TestPlayerHandler_ClosesWithTokenExpiredAtExp(t *testing.T) {
	h := hub.New(nil)
	wsURL := sessionServer(t, h, uuid.New())
	conn := dialSession(t, wsURL, uuid.NewString(), time.Now().Add(300*time.Millisecond))

	if code := readCloseCode(t, conn, 5*time.Second); code != sharedws.CloseTokenExpired {
		t.Fatalf("close code = %d, want %d", code, sharedws.CloseTokenExpired)
	}
}

// A revoked family (logout, reuse, role change) closes only its own
// sockets, with 4003; the player's other devices stay connected.
func TestHub_DisconnectSessionClosesOnlyThatFamily(t *testing.T) {
	h := hub.New(nil)
	playerID := uuid.New()
	wsURL := sessionServer(t, h, playerID)
	revoked, other := uuid.NewString(), uuid.NewString()
	exp := time.Now().Add(time.Hour)
	a1 := dialSession(t, wsURL, revoked, exp)
	a2 := dialSession(t, wsURL, revoked, exp)
	b := dialSession(t, wsURL, other, exp)
	waitPlayerSockets(t, h, playerID, 3)

	h.DisconnectSession(playerID, revoked)

	for i, c := range []*websocket.Conn{a1, a2} {
		if code := readCloseCode(t, c, 5*time.Second); code != sharedws.CloseSessionRevoked {
			t.Errorf("revoked socket %d: close code = %d, want %d", i, code, sharedws.CloseSessionRevoked)
		}
	}
	if code := readCloseCode(t, b, 300*time.Millisecond); code != -1 {
		t.Errorf("other family's socket closed with %d, want it open", code)
	}
}

// A ban closes every socket of the player with 4003. DisconnectPlayer used
// to queue an empty text frame instead of a close, so the socket stayed up.
func TestHub_DisconnectPlayerClosesEverySocket(t *testing.T) {
	h := hub.New(nil)
	playerID := uuid.New()
	wsURL := sessionServer(t, h, playerID)
	exp := time.Now().Add(time.Hour)
	a := dialSession(t, wsURL, uuid.NewString(), exp)
	b := dialSession(t, wsURL, uuid.NewString(), exp)
	waitPlayerSockets(t, h, playerID, 2)

	h.DisconnectPlayer(playerID)

	for i, c := range []*websocket.Conn{a, b} {
		if code := readCloseCode(t, c, 5*time.Second); code != sharedws.CloseSessionRevoked {
			t.Errorf("socket %d: close code = %d, want %d", i, code, sharedws.CloseSessionRevoked)
		}
	}
}

// waitPlayerSockets waits until the hub indexed n sockets for the player:
// the upgrade returns to the client before the handler subscribes.
func waitPlayerSockets(t *testing.T, h *hub.Hub, playerID uuid.UUID, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.PlayerSocketCount(playerID) < n {
		if time.Now().After(deadline) {
			t.Fatalf("hub has %d sockets for the player, want %d", h.PlayerSocketCount(playerID), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type setDenylist map[string]bool

func (d setDenylist) IsRevoked(_ context.Context, sid string) (bool, error) { return d[sid], nil }

// A handshake whose token belongs to a revoked family is refused by the
// shared auth middleware before the upgrade.
func TestHandshake_RevokedSessionRefused(t *testing.T) {
	secret := []byte("test-secret")
	revoked := uuid.NewString()
	h := hub.New(nil)
	rdb, _ := testutil.NewTestRedis(t)
	r := chi.NewRouter()
	r.With(middleware.Require(secret, setDenylist{revoked: true})).
		Get("/ws/players/{playerID}", PlayerHandler(h, presence.New(rdb), allVisible{}, nil, &fakeGameClient{}))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	sign := func(sid string) string {
		tok, err := gojwt.NewWithClaims(gojwt.SigningMethodHS256, middleware.Claims{
			PlayerID: uuid.New(), Role: "player", SessionID: sid,
			RegisteredClaims: gojwt.RegisteredClaims{ExpiresAt: gojwt.NewNumericDate(time.Now().Add(time.Minute))},
		}).SignedString(secret)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	dial := func(sid string) (*websocket.Conn, *http.Response, error) {
		hdr := http.Header{}
		hdr.Set("Cookie", middleware.CookieName+"="+sign(sid))
		return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws/players/x", hdr)
	}

	if _, resp, err := dial(revoked); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked family handshake: resp %v, err %v; want 401", resp, err)
	}
	conn, _, err := dial(uuid.NewString())
	if err != nil {
		t.Fatalf("active family handshake: %v", err)
	}
	_ = conn.Close()
}

// Browsers hide the status of a refused handshake, so the frontend probes
// the same path with a plain GET. That GET must report the connection cap
// (429) without holding a slot, and answer 400 (not an upgrade) otherwise.
func TestPlayerHandler_PlainGETReportsTheCap(t *testing.T) {
	h := hub.New(nil)
	playerID := uuid.New()
	wsURL := sessionServer(t, h, playerID)
	httpURL := "http" + strings.TrimPrefix(wsURL, "ws")

	get := func() int {
		resp, err := http.Get(httpURL)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if code := get(); code != http.StatusBadRequest {
		t.Fatalf("plain GET under the cap: %d, want 400", code)
	}
	exp := time.Now().Add(time.Hour)
	for range hub.MaxConnsPerPlayer {
		dialSession(t, wsURL, uuid.NewString(), exp)
	}
	if code := get(); code != http.StatusTooManyRequests {
		t.Fatalf("plain GET at the cap: %d, want 429", code)
	}
}
