package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/testutil"
	authjwt "github.com/recess/auth-service/internal/jwt"
	"github.com/recess/shared/middleware"
)

// failingSigner is a remote signer that passes the pre-flight check but
// fails to sign: OpenBao going down between the two.
type failingSigner struct{}

func (failingSigner) Available(context.Context) error { return nil }

func (failingSigner) Sign(context.Context, uuid.UUID, string, string, uuid.UUID) (string, error) {
	return "", errors.New("openbao: connection refused")
}

var _ authjwt.Signer = failingSigner{}

// signings reads recess_auth_token_signings_total{result}. The counter is
// global, so tests compare deltas.
func signings(result string) float64 {
	return testutil.ToFloat64(tokenSignings.WithLabelValues(result))
}

// assertSigningUnavailable checks the 503 body carries the stable code.
func assertSigningUnavailable(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503: %s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not JSON: %v", rec.Body.String(), err)
	}
	if body["error"] != ErrCodeSigningUnavailable {
		t.Fatalf("error %q, want %q", body["error"], ErrCodeSigningUnavailable)
	}
	if sessionCookie(rec) != nil {
		t.Fatal("a session cookie was set without a signed token")
	}
}

func TestHandleRefresh_SignerDownAnswersStableCode(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)
	h.keys.Signer = unavailableSigner{h.keys.Signer}

	before := signings(signResultUnavailable)
	assertSigningUnavailable(t, refreshWith(h, tok))
	if got := signings(signResultUnavailable) - before; got != 1 {
		t.Fatalf("unavailable signings grew by %v, want 1", got)
	}
	if !st.familyActive(sessID) {
		t.Fatal("family revoked by the refused refresh")
	}
}

// A signature that fails after the pre-flight check answers 503 too, and
// the refresh token is not exchanged: a retry with it succeeds whenever it
// comes, long after the grace window, and the family survives the outage.
func TestHandleRefresh_SignFailureNeverRevokesFamily(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	rev := &recordingRevoker{}
	h.revoker = rev
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	sessID, tok := st.newFamily(t, playerID)
	st.families[sessID].expiresAt = time.Now().Add(48 * time.Hour)

	local := h.keys.Signer
	h.keys.Signer = failingSigner{}
	before := signings(signResultFailed)
	assertSigningUnavailable(t, refreshWith(h, tok))
	if got := signings(signResultFailed) - before; got != 1 {
		t.Fatalf("failed signings grew by %v, want 1", got)
	}
	if c := responseCookie(refreshWith(h, tok), middleware.RefreshCookieName); c != nil {
		t.Fatalf("a failed signature must leave the refresh cookie alone, got %v", c)
	}

	h.keys.Signer = local
	st.now = func() time.Time { return time.Now().Add(RefreshGraceWindow + time.Hour) }
	if rec := refreshWith(h, tok); rec.Code != http.StatusNoContent {
		t.Fatalf("retry after the grace window: %d %s", rec.Code, rec.Body.String())
	}
	if !st.familyActive(sessID) || len(rev.calls) != 0 {
		t.Fatalf("the failed refresh revoked the family: active=%v calls=%+v", st.familyActive(sessID), rev.calls)
	}
}

func TestHandleRefresh_CountsSignedTokens(t *testing.T) {
	st := newMockStore()
	h := newHandler(st)
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	_, tok := st.newFamily(t, playerID)

	before := signings(signResultSigned)
	if rec := refreshWith(h, tok); rec.Code != http.StatusNoContent {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body.String())
	}
	if got := signings(signResultSigned) - before; got != 1 {
		t.Fatalf("signed grew by %v, want 1", got)
	}
}

// With the signer down, the GitHub callback redirects with the stable code
// and starts no family.
func TestGitHubCallback_SignerDownRedirectsWithCode(t *testing.T) {
	fakeGitHub(t, 42, "Alice", "alice@example.com")
	st := newMockStore()
	st.allowedEmails["alice@example.com"] = true
	h := newHandler(st)
	h.keys.Signer = unavailableSigner{h.keys.Signer}

	rec := callback(h, "state-1")
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/?error="+ErrCodeSigningUnavailable {
		t.Fatalf("status %d, location %q", rec.Code, rec.Header().Get("Location"))
	}
	if sessionCookie(rec) != nil {
		t.Fatal("session cookie set")
	}
	if len(st.families) != 0 {
		t.Fatalf("%d families started during the outage, want 0", len(st.families))
	}
}

func TestHandleBotLogin_SignerDown(t *testing.T) {
	t.Setenv("BOT_SERVICE_SECRET", "correct-horse")
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "bot_medium_1", Role: "player", IsBot: true}
	h := newHandler(st)
	h.keys.Signer = unavailableSigner{h.keys.Signer}

	assertSigningUnavailable(t, postBotLogin(t, h, "correct-horse", `{"player_id":"`+playerID.String()+`"}`))
	if len(st.families) != 0 {
		t.Fatalf("%d families started during the outage, want 0", len(st.families))
	}
}

func TestHandleTestLogin_SignFails(t *testing.T) {
	t.Setenv("TEST_MODE", "true")
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	h := newHandler(st)
	h.keys.Signer = failingSigner{}

	req := httptest.NewRequest(http.MethodGet, "/auth/test-login?player_id="+playerID.String(), nil)
	rec := httptest.NewRecorder()
	h.HandleTestLogin(rec, req)
	assertSigningUnavailable(t, rec)
}

// Routes that do not sign keep working with the signer down.
func TestNonSigningRoutes_WorkWithSignerDown(t *testing.T) {
	st := newMockStore()
	playerID := uuid.New()
	st.players[playerID] = Player{ID: playerID, Username: "alice", Role: "player"}
	h := newHandler(st)
	h.keys.Signer = unavailableSigner{failingSigner{}}

	rec := httptest.NewRecorder()
	h.HandleMe(rec, withAuth(httptest.NewRequest(http.MethodGet, "/auth/me", nil), playerID, "player"))
	if rec.Code != http.StatusOK {
		t.Fatalf("/auth/me: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.HandleJWKS(rec, httptest.NewRequest(http.MethodGet, JWKSPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("JWKS: %d", rec.Code)
	}

	// Logout verifies the token it is given; the signer is not involved.
	sessID, _ := st.newFamily(t, playerID)
	token, err := testKeys.Signer.Sign(context.Background(), playerID, "alice", "player", sessID)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: token})
	rec = httptest.NewRecorder()
	h.HandleLogout(rec, req)
	if rec.Code != http.StatusNoContent || st.familyActive(sessID) {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
}
