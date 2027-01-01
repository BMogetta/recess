package handler

import (
	"encoding/json"
	"errors"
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
	assertLoginError(t, rec, ErrCodeInvalidState)
}

// assertLoginError checks a callback failure lands on the login page with
// code and issues no session.
func assertLoginError(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status %d, want a 307 to the login page", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/?error="+code {
		t.Fatalf("location %q, want /?error=%s", loc, code)
	}
	if sessionCookie(rec) != nil {
		t.Fatal("a failed sign-in set a session cookie")
	}
}

// Every callback failure redirects to the login page with a code it
// explains, never a bare error page.
func TestGitHubCallback_FailuresRedirectWithCode(t *testing.T) {
	dbDown := errors.New("conn refused")
	cases := []struct {
		name   string
		query  string
		cookie bool
		setup  func(t *testing.T, st *mockStore)
		want   string
	}{
		{name: "no state cookie", query: "code=abc&state=s1", want: ErrCodeInvalidState},
		{name: "consent cancelled", query: "error=access_denied&state=s1", cookie: true, want: ErrCodeAccessDenied},
		{name: "other GitHub error", query: "error=application_suspended&state=s1", cookie: true, want: ErrCodeGitHubUnavailable},
		{name: "GitHub refuses the code", query: "code=abc&state=s1", cookie: true, want: ErrCodeGitHubUnavailable,
			setup: func(t *testing.T, _ *mockStore) { failGitHub(t, "/login/oauth/access_token") }},
		{name: "user API down", query: "code=abc&state=s1", cookie: true, want: ErrCodeGitHubUnavailable,
			setup: func(t *testing.T, _ *mockStore) { failGitHub(t, "/user") }},
		{name: "email API down", query: "code=abc&state=s1", cookie: true, want: ErrCodeGitHubUnavailable,
			setup: func(t *testing.T, _ *mockStore) { failGitHub(t, "/user/emails") }},
		{name: "no verified email", query: "code=abc&state=s1", cookie: true, want: ErrCodeEmailUnverified,
			setup: func(t *testing.T, _ *mockStore) { fakeGitHubEmails(t, false) }},
		{name: "not invited", query: "code=abc&state=s1", cookie: true, want: ErrCodeEmailNotAllowed,
			setup: func(_ *testing.T, st *mockStore) { delete(st.allowedEmails, "alice@example.com") }},
		{name: "allow list unreadable", query: "code=abc&state=s1", cookie: true, want: ErrCodeInternal,
			setup: func(_ *testing.T, st *mockStore) { st.allowErr = dbDown }},
		{name: "identity write fails", query: "code=abc&state=s1", cookie: true, want: ErrCodeInternal,
			setup: func(_ *testing.T, st *mockStore) { st.upsertErr = dbDown }},
		{name: "player unreadable", query: "code=abc&state=s1", cookie: true, want: ErrCodeInternal,
			setup: func(_ *testing.T, st *mockStore) { st.getPlayerErr = dbDown }},
		{name: "ban unreadable", query: "code=abc&state=s1", cookie: true, want: ErrCodeInternal,
			setup: func(_ *testing.T, st *mockStore) { st.banErr = dbDown }},
		{name: "family write fails", query: "code=abc&state=s1", cookie: true, want: ErrCodeInternal,
			setup: func(_ *testing.T, st *mockStore) { st.createErr = dbDown }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeGitHub(t, 42, "Alice", "alice@example.com")
			st := newMockStore()
			st.allowedEmails["alice@example.com"] = true
			if tc.setup != nil {
				tc.setup(t, st)
			}
			h := newHandler(st)
			req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?"+tc.query, nil)
			if tc.cookie {
				req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: encodeOAuthState(h.keys.OAuthState, "s1", testVerifier, time.Now())})
			}
			rec := httptest.NewRecorder()
			h.HandleGitHubCallback(rec, req)
			assertLoginError(t, rec, tc.want)
		})
	}
}

// failGitHub makes one endpoint of the fake GitHub answer 502.
func failGitHub(t *testing.T, path string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	switch path {
	case "/login/oauth/access_token":
		githubTokenURL = srv.URL
	case "/user":
		githubUserURL = srv.URL
	default:
		githubEmailURL = srv.URL
	}
}

// fakeGitHubEmails serves an email list whose primary address is verified
// or not.
func fakeGitHubEmails(t *testing.T, verified bool) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"email": "alice@example.com", "primary": true, "verified": verified}})
	}))
	t.Cleanup(srv.Close)
	githubEmailURL = srv.URL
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
		assertLoginError(t, rec, ErrCodeInvalidState)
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
	assertLoginError(t, rec, ErrCodeGitHubUnavailable)
}

// RFC 7636 appendix B test vector.
func TestPKCEChallenge_RFC7636Vector(t *testing.T) {
	if got := pkceChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("challenge = %q", got)
	}
}
