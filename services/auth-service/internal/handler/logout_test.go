package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/auth-service/internal/revocation"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/middleware/tokentest"
	"github.com/recess/shared/testutil"
	"github.com/redis/go-redis/v9"
)

// newAuthServer serves the real /auth routes with a cookie jar client, so
// cookie Path scoping behaves as it does in a browser.
func newAuthServer(t *testing.T, st *mockStore) (*httptest.Server, *http.Client) {
	t.Helper()
	srv, c, _ := newAuthServerWithDenylist(t, st)
	return srv, c
}

// newAuthServerWithDenylist wires the real revocation announcer and the
// denylist-checking middleware on an in-memory Redis.
func newAuthServerWithDenylist(t *testing.T, st *mockStore) (*httptest.Server, *http.Client, *redis.Client) {
	t.Helper()
	t.Setenv("TEST_MODE", "true")
	rdb, _ := testutil.NewTestRedis(t)
	h := newHandler(st)
	h.revoker = revocation.New(rdb)
	r := chi.NewRouter()
	h.Mount(r, middleware.Require(h.keys.Verifier, middleware.NewRedisDenylist(rdb)), testSchemas(t))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return srv, &http.Client{Jar: jar}, rdb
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

func expiredToken(t *testing.T, playerID, sessionID uuid.UUID) string {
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
	return testIssuer.Sign(t, c)
}

// A player idle past the 15 min access TTL clicks logout. Before, the auth
// middleware answered 401 token_expired: nothing was revoked and the cookies
// stayed, so the next visit refreshed straight back in.
func TestLogout_WithExpiredAccessToken(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, _ := st.newFamily(t, playerID)
	srv, client := newAuthServer(t, st)

	resp := post(t, client, srv.URL+"/auth/logout",
		&http.Cookie{Name: middleware.CookieName, Value: expiredToken(t, playerID, sessID)})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout with expired token: got %d, want 204", resp.StatusCode)
	}
	if st.familyActive(sessID) {
		t.Fatal("family still active after logout")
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
	for _, path := range []string{"/auth/logout", "/auth/refresh/logout"} {
		t.Run(path, func(t *testing.T) { rejectsMissingOrForgedToken(t, path) })
	}
}

func rejectsMissingOrForgedToken(t *testing.T, path string) {
	st := newMockStore()
	srv, client := newAuthServer(t, st)

	resp := post(t, client, srv.URL+path)
	if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
		t.Fatalf("no cookie: status %d, %d Set-Cookie", resp.StatusCode, len(resp.Cookies()))
	}

	claims := tokentest.Claims(uuid.New(), "player")
	foreignKey := tokentest.New(t).Sign(t, claims)
	// Algorithm confusion: HS256 keyed by the public key, under its kid.
	hs := gojwt.NewWithClaims(gojwt.SigningMethodHS256, claims)
	hs.Header["kid"] = testIssuer.KID
	hs256, err := hs.SignedString([]byte(testIssuer.PublicKey()))
	if err != nil {
		t.Fatal(err)
	}
	for name, forged := range map[string]string{"foreign key": foreignKey, "hs256": hs256} {
		resp = post(t, client, srv.URL+path, &http.Cookie{Name: middleware.CookieName, Value: forged})
		if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
			t.Fatalf("%s token: status %d, %d Set-Cookie", name, resp.StatusCode, len(resp.Cookies()))
		}
	}
}

// A token's sid can only revoke a session of the same player.
func TestLogout_CannotRevokeAnotherPlayersSession(t *testing.T) {
	st := newMockStore()
	alice, bob := uuid.New(), uuid.New()
	bobSess, _ := st.newFamily(t, bob)
	srv, client := newAuthServer(t, st)

	tok := expiredToken(t, alice, bobSess)
	resp := post(t, client, srv.URL+"/auth/logout",
		&http.Cookie{Name: middleware.CookieName, Value: tok})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if !st.familyActive(bobSess) {
		t.Fatal("alice's logout revoked bob's family")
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
	var access string
	for _, c := range resp.Cookies() {
		if c.Name == middleware.CookieName {
			access = c.Value
		}
	}
	claims, err := newHandler(st).keys.Verifier.Verify(access)
	if err != nil {
		t.Fatal(err)
	}
	sid, err := uuid.Parse(claims.SessionID)
	if err != nil || !st.familyActive(sid) {
		t.Fatalf("sid = %q is not an active family", claims.SessionID)
	}
}

// Logout locks out the family's access token at once, not when it expires:
// a copy of the cookie taken before logout is refused by the middleware.
func TestLogout_DenylistsTheAccessToken(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	srv, client, _ := newAuthServerWithDenylist(t, st)

	resp, err := client.Get(srv.URL + "/auth/test-login?player_id=" + playerID.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	base, _ := url.Parse(srv.URL + "/")
	var access *http.Cookie
	for _, c := range client.Jar.Cookies(base) {
		if c.Name == middleware.CookieName {
			access = c
		}
	}
	if access == nil {
		t.Fatal("no access cookie after login")
	}
	me := func() *http.Response {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: access.Value})
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := me(); r.StatusCode != http.StatusOK {
		t.Fatalf("/auth/me before logout: %d", r.StatusCode)
	}
	if resp := post(t, client, srv.URL+"/auth/logout"); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	r := me()
	defer r.Body.Close()
	var body map[string]string
	_ = json.NewDecoder(r.Body).Decode(&body)
	if r.StatusCode != http.StatusUnauthorized || body["error"] != "session_revoked" {
		t.Fatalf("/auth/me after logout: %d %v, want 401 session_revoked", r.StatusCode, body)
	}
}

// After a key rotation the access token no longer verifies. Logout through
// the refresh cookie path still finds and revokes the family, so the player
// does not refresh straight back in.
func TestLogout_FallsBackToRefreshFamilyAfterKeyRotation(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, refresh := st.newFamily(t, playerID)
	srv, client, rdb := newAuthServerWithDenylist(t, st)

	rotatedOut := tokentest.New(t).Sign(t, tokentest.Claims(playerID, "player"))
	resp := post(t, client, srv.URL+"/auth/refresh/logout",
		&http.Cookie{Name: middleware.CookieName, Value: rotatedOut},
		&http.Cookie{Name: middleware.RefreshCookieName, Value: refresh})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: got %d, want 204", resp.StatusCode)
	}
	if st.familyActive(sessID) {
		t.Fatal("family still active after logout")
	}
	if ok, err := middleware.NewRedisDenylist(rdb).IsRevoked(context.Background(), sessID.String()); err != nil || !ok {
		t.Errorf("family not denylisted (ok=%v err=%v)", ok, err)
	}
	if rec := refreshWith(newHandler(st), refresh); rec.Code != http.StatusUnauthorized {
		t.Errorf("refresh after logout: got %d, want 401", rec.Code)
	}
}

// The refresh path also accepts a valid access token, like /auth/logout.
func TestLogout_RefreshPathWithValidAccessToken(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	sessID, _ := st.newFamily(t, playerID)
	srv, client := newAuthServer(t, st)

	resp := post(t, client, srv.URL+"/auth/refresh/logout",
		&http.Cookie{Name: middleware.CookieName, Value: expiredToken(t, playerID, sessID)})
	if resp.StatusCode != http.StatusNoContent || st.familyActive(sessID) {
		t.Fatalf("logout: status %d, family active %v", resp.StatusCode, st.familyActive(sessID))
	}
}

// A refresh cookie of a family that is already gone still signs the browser
// out: there is nothing to revoke, and the cookies are cleared.
func TestLogout_StaleRefreshCookieClearsCookies(t *testing.T) {
	st := newMockStore()
	srv, client := newAuthServer(t, st)

	resp := post(t, client, srv.URL+"/auth/refresh/logout",
		&http.Cookie{Name: middleware.RefreshCookieName, Value: "unknown-token"})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: got %d, want 204", resp.StatusCode)
	}
	if len(resp.Cookies()) != 2 {
		t.Fatalf("expected both cookies cleared, got %d", len(resp.Cookies()))
	}
}

// A failure to find or revoke the family answers 500 and keeps the cookies,
// so the client does not believe it signed out.
func TestLogout_StoreErrorKeepsCookies(t *testing.T) {
	dbDown := errors.New("conn refused")
	for name, fail := range map[string]func(*mockStore){
		"find family":   func(m *mockStore) { m.findErr = dbDown },
		"revoke family": func(m *mockStore) { m.revokeErr = dbDown },
	} {
		t.Run(name, func(t *testing.T) {
			st := newMockStore()
			playerID := uuid.New()
			sessID, refresh := st.newFamily(t, playerID)
			fail(st)
			srv, client := newAuthServer(t, st)

			resp := post(t, client, srv.URL+"/auth/refresh/logout",
				&http.Cookie{Name: middleware.RefreshCookieName, Value: refresh})
			if resp.StatusCode != http.StatusInternalServerError || len(resp.Cookies()) != 0 {
				t.Fatalf("status %d, %d Set-Cookie; want 500 and none", resp.StatusCode, len(resp.Cookies()))
			}
			if !st.familyActive(sessID) {
				t.Fatal("family revoked although logout failed")
			}
		})
	}
}

// A token without a sid claim names no family: logout still clears cookies.
func TestLogout_TokenWithoutSessionID(t *testing.T) {
	st := newMockStore()
	srv, client := newAuthServer(t, st)
	claims := tokentest.Claims(uuid.New(), "player")
	claims.SessionID = ""
	tok := testIssuer.Sign(t, claims)

	resp := post(t, client, srv.URL+"/auth/logout", &http.Cookie{Name: middleware.CookieName, Value: tok})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: got %d, want 204", resp.StatusCode)
	}
}

// A token whose sid names no live family does not hide the refresh cookie's
// family: both are checked, so no family the browser holds survives.
func TestLogout_RevokesRefreshFamilyBesideTokenFamily(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	tokenFam, _ := st.newFamily(t, playerID)
	cookieFam, refresh := st.newFamily(t, playerID)
	srv, client := newAuthServer(t, st)

	resp := post(t, client, srv.URL+"/auth/refresh/logout",
		&http.Cookie{Name: middleware.CookieName, Value: expiredToken(t, playerID, tokenFam)},
		&http.Cookie{Name: middleware.RefreshCookieName, Value: refresh})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: got %d, want 204", resp.StatusCode)
	}
	if st.familyActive(tokenFam) || st.familyActive(cookieFam) {
		t.Fatalf("families still active: token %v, cookie %v", st.familyActive(tokenFam), st.familyActive(cookieFam))
	}
}
