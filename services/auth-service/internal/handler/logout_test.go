package handler

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// newAuthServer serves the real /auth routes with a cookie jar client, so
// cookie Path scoping behaves as it does in a browser.
func newAuthServer(t *testing.T, st *mockStore) (*httptest.Server, *http.Client) {
	t.Helper()
	t.Setenv("TEST_MODE", "true")
	h := newHandler(st)
	r := chi.NewRouter()
	h.Mount(r, middleware.Require(h.jwtSecret, nil))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return srv, &http.Client{Jar: jar}
}

func post(t *testing.T, c *http.Client, u string, cookies ...*http.Cookie) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}

// The browser never sends the refresh cookie (Path=/auth/refresh) to
// /auth/logout, so logout must find the session some other way. Before the
// sid claim, logout left the refresh session valid for its full 7 days.
func TestLogout_RevokesRefreshSessionTheBrowserDoesNotSend(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	srv, client := newAuthServer(t, st)

	resp, err := client.Get(srv.URL + "/auth/test-login?player_id=" + playerID.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("test-login: %d", resp.StatusCode)
	}
	refreshURL, _ := url.Parse(srv.URL + "/auth/refresh")
	var refresh *http.Cookie
	for _, c := range client.Jar.Cookies(refreshURL) {
		if c.Name == middleware.RefreshCookieName {
			refresh = c
		}
	}
	if refresh == nil {
		t.Fatal("no refresh cookie after login")
	}

	if resp := post(t, client, srv.URL+"/auth/logout"); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}

	// A copy of the refresh token taken before logout must be dead.
	replay := post(t, &http.Client{}, srv.URL+"/auth/refresh",
		&http.Cookie{Name: middleware.RefreshCookieName, Value: refresh.Value})
	if replay.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: got %d, want 401", replay.StatusCode)
	}
}

func expiredToken(t *testing.T, secret []byte, playerID, sessionID uuid.UUID) string {
	t.Helper()
	past := time.Now().Add(-time.Hour)
	c := middleware.Claims{
		PlayerID:  playerID,
		Username:  "alice",
		Role:      "player",
		SessionID: sessionID.String(),
		RegisteredClaims: gojwt.RegisteredClaims{
			IssuedAt:  gojwt.NewNumericDate(past.Add(-middleware.JWTTTL)),
			ExpiresAt: gojwt.NewNumericDate(past),
		},
	}
	raw, err := gojwt.NewWithClaims(gojwt.SigningMethodHS256, c).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// A player idle past the 15 min access TTL clicks logout. Before, the auth
// middleware answered 401 token_expired: nothing was revoked and the cookies
// stayed, so the next visit refreshed straight back in.
func TestLogout_WithExpiredAccessToken(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, _ := st.CreateSession(context.Background(), CreateSessionParams{PlayerID: playerID, ExpiresAt: time.Now().Add(time.Hour)})
	srv, client := newAuthServer(t, st)
	h := newHandler(st)

	resp := post(t, client, srv.URL+"/auth/logout",
		&http.Cookie{Name: middleware.CookieName, Value: expiredToken(t, h.jwtSecret, playerID, sessID)})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout with expired token: got %d, want 204", resp.StatusCode)
	}
	if _, err := st.GetSession(context.Background(), sessID); err == nil {
		t.Fatal("session still active after logout")
	}
	cleared := 0
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			cleared++
		}
	}
	if cleared != 2 {
		t.Fatalf("expected both cookies cleared, got %d", cleared)
	}
}

func TestLogout_RejectsMissingOrForgedToken(t *testing.T) {
	st := newMockStore()
	srv, client := newAuthServer(t, st)

	resp := post(t, client, srv.URL+"/auth/logout")
	if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
		t.Fatalf("no cookie: status %d, %d Set-Cookie", resp.StatusCode, len(resp.Cookies()))
	}

	forged := expiredToken(t, []byte("not-the-server-secret"), uuid.New(), uuid.New())
	resp = post(t, client, srv.URL+"/auth/logout", &http.Cookie{Name: middleware.CookieName, Value: forged})
	if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
		t.Fatalf("forged token: status %d, %d Set-Cookie", resp.StatusCode, len(resp.Cookies()))
	}
}

// A token's sid can only revoke a session of the same player.
func TestLogout_CannotRevokeAnotherPlayersSession(t *testing.T) {
	st := newMockStore()
	alice, bob := uuid.New(), uuid.New()
	bobSess, _ := st.CreateSession(context.Background(), CreateSessionParams{PlayerID: bob, ExpiresAt: time.Now().Add(time.Hour)})
	srv, client := newAuthServer(t, st)
	h := newHandler(st)

	tok := expiredToken(t, h.jwtSecret, alice, bobSess)
	resp := post(t, client, srv.URL+"/auth/logout",
		&http.Cookie{Name: middleware.CookieName, Value: tok},
		&http.Cookie{Name: middleware.RefreshCookieName, Value: bobSess.String()})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if _, err := st.GetSession(context.Background(), bobSess); err != nil {
		t.Fatal("alice's logout revoked bob's session")
	}
}

func TestLoginTokens_CarrySessionID(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	srv, client := newAuthServer(t, st)

	resp, err := client.Get(srv.URL + "/auth/test-login?player_id=" + playerID.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	var access, refresh string
	for _, c := range resp.Cookies() {
		switch c.Name {
		case middleware.CookieName:
			access = c.Value
		case middleware.RefreshCookieName:
			refresh = c.Value
		}
	}
	claims, err := middleware.VerifyToken(newHandler(st).jwtSecret, access)
	if err != nil {
		t.Fatal(err)
	}
	if claims.SessionID == "" || claims.SessionID != refresh {
		t.Fatalf("sid = %q, refresh session = %q", claims.SessionID, refresh)
	}
}
