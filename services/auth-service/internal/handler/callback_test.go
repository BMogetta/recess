package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// testVerifier is the PKCE verifier the callback helper plants in the state
// cookie; fakeGitHub only issues a token when the exchange presents it.
const testVerifier = "test-verifier-0123456789-abcdefghijklmnopqrstuv"

// fakeGitHub serves the three GitHub endpoints the callback calls. Like
// GitHub, the token endpoint refuses an exchange whose code_verifier does
// not match the challenge the authorize request carried.
func fakeGitHub(t *testing.T, ghID int64, login, email string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		if pkceChallenge(r.URL.Query().Get("code_verifier")) != pkceChallenge(testVerifier) {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "gh-token"})
	})
	mux.HandleFunc("/user", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": ghID, "login": login})
	})
	mux.HandleFunc("/user/emails", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"email": email, "primary": true, "verified": true}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	oldToken, oldUser, oldEmail := githubTokenURL, githubUserURL, githubEmailURL
	githubTokenURL, githubUserURL, githubEmailURL = srv.URL+"/login/oauth/access_token", srv.URL+"/user", srv.URL+"/user/emails"
	t.Cleanup(func() { githubTokenURL, githubUserURL, githubEmailURL = oldToken, oldUser, oldEmail })
}

func callback(h *Handler, state string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=abc&state="+state, nil)
	req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: encodeOAuthState(h.keys.OAuthState, state, testVerifier, time.Now())})
	rec := httptest.NewRecorder()
	h.HandleGitHubCallback(rec, req)
	return rec
}

func sessionCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.CookieName && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestGitHubCallback_IssuesSession(t *testing.T) {
	fakeGitHub(t, 42, "Alice", "alice@example.com")
	st := newMockStore()
	st.allowedEmails["alice@example.com"] = true
	h := newHandler(st)

	rec := callback(h, "state-1")
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/" {
		t.Fatalf("status %d, location %q", rec.Code, rec.Header().Get("Location"))
	}
	if sessionCookie(rec) == nil {
		t.Fatal("no session cookie")
	}
}

// The callback deletes the state cookie with the attributes it was set with.
func TestGitHubCallback_ClearsStateCookie(t *testing.T) {
	fakeGitHub(t, 42, "Alice", "alice@example.com")
	st := newMockStore()
	st.allowedEmails["alice@example.com"] = true
	h := newHandler(st)

	rec := callback(h, "state-1")
	var cleared *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == oauthStateCookie {
			cleared = c
		}
	}
	if cleared == nil {
		t.Fatal("state cookie not cleared")
	}
	if cleared.MaxAge >= 0 || cleared.Path != "/auth" || !cleared.HttpOnly ||
		cleared.Secure != h.secure || cleared.SameSite != http.SameSiteLaxMode {
		t.Errorf("cleared state cookie = %+v, want MaxAge<0, Path /auth, HttpOnly, Secure %v, SameSite Lax", cleared, h.secure)
	}
}

// A ban revoked the player's sessions, but signing in again through GitHub
// issued fresh tokens: the ban did not keep the player out.
func TestGitHubCallback_RefusesBannedPlayer(t *testing.T) {
	fakeGitHub(t, 7, "mallory", "mallory@example.com")
	st := newMockStore()
	st.allowedEmails["mallory@example.com"] = true
	h := newHandler(st)

	// First login creates the player; then the player is banned.
	if rec := callback(h, "s1"); sessionCookie(rec) == nil {
		t.Fatal("setup login failed")
	}
	var playerID uuid.UUID
	for id := range st.players {
		playerID = id
	}
	st.bannedPlayers[playerID] = true
	before := len(st.families)

	rec := callback(h, "s2")
	if sessionCookie(rec) != nil {
		t.Fatal("banned player received a session cookie")
	}
	if loc := rec.Header().Get("Location"); loc != "/?error=account_banned" {
		t.Fatalf("location = %q", loc)
	}
	if len(st.families) != before {
		t.Fatal("banned player got a new refresh session")
	}
}

func TestGitHubCallback_RejectsStateMismatch(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=abc&state=attacker", nil)
	req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: encodeOAuthState(h.keys.OAuthState, "victim", testVerifier, time.Now())})
	rec := httptest.NewRecorder()
	h.HandleGitHubCallback(rec, req)
	if rec.Code != http.StatusBadRequest || sessionCookie(rec) != nil {
		t.Fatalf("status %d", rec.Code)
	}
}

// The state cookie is signed: a client cannot plant its own state/verifier
// pair (for example to pair a stolen code with a verifier it chose).
func TestGitHubCallback_RejectsUnsignedStateCookie(t *testing.T) {
	fakeGitHub(t, 7, "mallory", "mallory@example.com")
	st := newMockStore()
	st.allowedEmails["mallory@example.com"] = true
	h := newHandler(st)
	for _, value := range []string{
		"s1",
		"s1." + testVerifier + ".1.forged",
		encodeOAuthState([]byte("another-secret"), "s1", testVerifier, time.Now()),
		// Validly signed but older than the sign-in window.
		encodeOAuthState(h.keys.OAuthState, "s1", testVerifier, time.Now().Add(-oauthStateTTL-time.Second)),
	} {
		req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=abc&state=s1", nil)
		req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: value})
		rec := httptest.NewRecorder()
		h.HandleGitHubCallback(rec, req)
		if rec.Code != http.StatusBadRequest || sessionCookie(rec) != nil {
			t.Errorf("cookie %q: status %d", value, rec.Code)
		}
	}
}

// The code exchange sends the verifier from the cookie: with another one
// GitHub refuses the code and no session is issued.
func TestGitHubCallback_SendsTheCookieVerifier(t *testing.T) {
	fakeGitHub(t, 8, "bob", "bob@example.com")
	st := newMockStore()
	st.allowedEmails["bob@example.com"] = true
	h := newHandler(st)
	req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=abc&state=s1", nil)
	req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: encodeOAuthState(h.keys.OAuthState, "s1", "some-other-verifier-0123456789-abcdefghijkl", time.Now())})
	rec := httptest.NewRecorder()
	h.HandleGitHubCallback(rec, req)
	if rec.Code != http.StatusBadGateway || sessionCookie(rec) != nil {
		t.Fatalf("wrong verifier: status %d, want 502 and no session", rec.Code)
	}
}

// RFC 7636 appendix B test vector.
func TestPKCEChallenge_RFC7636Vector(t *testing.T) {
	if got := pkceChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("challenge = %q", got)
	}
}
