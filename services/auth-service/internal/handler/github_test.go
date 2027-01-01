package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGithubGET_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing or wrong Authorization header")
		}
		if err := json.NewEncoder(w).Encode(map[string]string{"login": "alice"}); err != nil {
			t.Fatal(err)
		}
	}))
	defer srv.Close()

	var result struct {
		Login string `json:"login"`
	}
	err := githubGET(context.Background(), "test-token", srv.URL, &result)
	if err != nil {
		t.Fatalf("githubGET: %v", err)
	}
	if result.Login != "alice" {
		t.Errorf("expected alice, got %s", result.Login)
	}
}

func TestGithubGET_NonOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	var result struct{}
	err := githubGET(context.Background(), "bad-token", srv.URL, &result)
	if err == nil {
		t.Error("expected error for non-200 status")
	}
}

// pointAt serves handler as a fake GitHub endpoint and points url at it for
// the rest of the test.
func pointAt(t *testing.T, url *string, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	old := *url
	*url = srv.URL
	t.Cleanup(func() { *url = old })
}

func serveEmails(t *testing.T, emails []githubEmail) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if err := json.NewEncoder(w).Encode(emails); err != nil {
			t.Error(err)
		}
	}
}

func TestExchangeCode_Success(t *testing.T) {
	pointAt(t, &githubTokenURL, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		q := r.URL.Query()
		for key, want := range map[string]string{
			"client_id":     "cid",
			"client_secret": "csecret",
			"code":          "abc123",
			"code_verifier": "verifier",
		} {
			if got := q.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		if err := json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-xyz"}); err != nil {
			t.Error(err)
		}
	})

	token, err := exchangeCode(context.Background(), "cid", "csecret", "abc123", "verifier")
	if err != nil {
		t.Fatalf("exchangeCode: %v", err)
	}
	if token != "tok-xyz" {
		t.Errorf("token = %q, want tok-xyz", token)
	}
}

func TestExchangeCode_ErrorResponse(t *testing.T) {
	pointAt(t, &githubTokenURL, func(w http.ResponseWriter, _ *http.Request) {
		// GitHub answers 200 with an error field for a bad or reused code.
		if err := json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"}); err != nil {
			t.Error(err)
		}
	})

	token, err := exchangeCode(context.Background(), "cid", "csecret", "used", "verifier")
	if err == nil || !strings.Contains(err.Error(), "bad_verification_code") {
		t.Fatalf("err = %v, want the GitHub error", err)
	}
	if token != "" {
		t.Errorf("token = %q, want empty", token)
	}
}

func TestExchangeCode_UndecodableResponse(t *testing.T) {
	pointAt(t, &githubTokenURL, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	})

	if _, err := exchangeCode(context.Background(), "cid", "csecret", "abc", "verifier"); err == nil {
		t.Fatal("expected an error for a non-JSON response")
	}
}

func TestFetchPrimaryEmail_PicksVerifiedPrimary(t *testing.T) {
	pointAt(t, &githubEmailURL, serveEmails(t, []githubEmail{
		{Email: "secondary@example.com", Primary: false, Verified: true},
		{Email: "unverified@example.com", Primary: true, Verified: false},
		{Email: "primary@example.com", Primary: true, Verified: true},
	}))

	got, err := fetchPrimaryEmail(context.Background(), "tok")
	if err != nil {
		t.Fatalf("fetchPrimaryEmail: %v", err)
	}
	if got != "primary@example.com" {
		t.Errorf("email = %q, want primary@example.com", got)
	}
}

func TestFetchPrimaryEmail_NoVerifiedPrimary(t *testing.T) {
	pointAt(t, &githubEmailURL, serveEmails(t, []githubEmail{
		{Email: "nope@example.com", Primary: false, Verified: true},
		{Email: "unverified@example.com", Primary: true, Verified: false},
	}))

	got, err := fetchPrimaryEmail(context.Background(), "tok")
	if !errors.Is(err, errNoVerifiedEmail) {
		t.Fatalf("err = %v, want errNoVerifiedEmail", err)
	}
	if got != "" {
		t.Errorf("email = %q, want empty", got)
	}
}

func TestFetchPrimaryEmail_UpstreamError(t *testing.T) {
	pointAt(t, &githubEmailURL, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	if _, err := fetchPrimaryEmail(context.Background(), "tok"); err == nil || errors.Is(err, errNoVerifiedEmail) {
		t.Fatalf("err = %v, want the upstream status error", err)
	}
}

func TestFetchGitHubUser(t *testing.T) {
	pointAt(t, &githubUserURL, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q, want Bearer tok", got)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"id": 42, "login": "alice", "avatar_url": "https://avatars.example/42"}); err != nil {
			t.Error(err)
		}
	})

	u, err := fetchGitHubUser(context.Background(), "tok")
	if err != nil {
		t.Fatalf("fetchGitHubUser: %v", err)
	}
	if u != (githubUser{ID: 42, Login: "alice", AvatarURL: "https://avatars.example/42"}) {
		t.Errorf("user = %+v", u)
	}
}
