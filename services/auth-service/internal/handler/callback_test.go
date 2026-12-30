package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// fakeGitHub serves the three GitHub endpoints the callback calls.
func fakeGitHub(t *testing.T, ghID int64, login, email string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, _ *http.Request) {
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
	req.AddCookie(&http.Cookie{Name: "oauth_state", Value: state})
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
	req.AddCookie(&http.Cookie{Name: "oauth_state", Value: "victim"})
	rec := httptest.NewRecorder()
	h.HandleGitHubCallback(rec, req)
	if rec.Code != http.StatusBadRequest || sessionCookie(rec) != nil {
		t.Fatalf("status %d", rec.Code)
	}
}
