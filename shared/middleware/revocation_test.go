package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func newDenylist(t *testing.T) (*RedisDenylist, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewRedisDenylist(rdb), mr
}

func serveWithToken(t *testing.T, denylist SessionDenylist, claims Claims) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	reached := false
	h := Require(testSecret, denylist)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		if sid, _ := SessionIDFromContext(r.Context()); sid != claims.SessionID {
			t.Errorf("sid in context = %q, want %q", sid, claims.SessionID)
		}
		if exp, ok := TokenExpiryFromContext(r.Context()); !ok || !exp.Equal(claims.ExpiresAt.Time) {
			t.Errorf("token expiry in context = %v (ok=%v), want %v", exp, ok, claims.ExpiresAt.Time)
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: signToken(t, claims, testSecret)})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w, reached
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body["error"]
}

func TestRequire_RevokedSessionRejected(t *testing.T) {
	dl, _ := newDenylist(t)
	claims := validClaims(uuid.New())
	if err := dl.Revoke(context.Background(), claims.SessionID); err != nil {
		t.Fatal(err)
	}

	w, reached := serveWithToken(t, dl, claims)
	if reached {
		t.Fatal("handler reached with a revoked session")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if got := errorCode(t, w); got != "session_revoked" {
		t.Errorf("error = %q, want session_revoked", got)
	}
}

func TestRequire_OtherSessionOfSamePlayerStillAccepted(t *testing.T) {
	dl, _ := newDenylist(t)
	pid := uuid.New()
	if err := dl.Revoke(context.Background(), uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	w, reached := serveWithToken(t, dl, validClaims(pid))
	if !reached || w.Code != http.StatusOK {
		t.Fatalf("status = %d reached = %v, want 200 for an unrevoked family", w.Code, reached)
	}
}

func TestRequire_TokenWithoutSidRejected(t *testing.T) {
	dl, _ := newDenylist(t)
	claims := validClaims(uuid.New())
	claims.SessionID = ""
	w, reached := serveWithToken(t, dl, claims)
	if reached || w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d reached = %v, want 401 for a token without sid", w.Code, reached)
	}
}

type failingDenylist struct{}

func (failingDenylist) IsRevoked(context.Context, string) (bool, error) {
	return false, errors.New("redis down")
}

func TestRequire_DenylistErrorFailsClosed(t *testing.T) {
	w, reached := serveWithToken(t, failingDenylist{}, validClaims(uuid.New()))
	if reached {
		t.Fatal("handler reached although the denylist could not be read")
	}
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	if got := errorCode(t, w); got != "session_check_unavailable" {
		t.Errorf("error = %q, want session_check_unavailable", got)
	}
}

func TestRedisDenylist_EntryOutlivesTheAccessTokenLifetime(t *testing.T) {
	dl, mr := newDenylist(t)
	sid := uuid.NewString()
	if err := dl.Revoke(context.Background(), sid); err != nil {
		t.Fatal(err)
	}
	if ttl := mr.TTL(RevokedSessionKey(sid)); ttl != RevokedSessionTTL || ttl <= JWTTTL {
		t.Errorf("TTL = %v, want %v (longer than the access token lifetime)", ttl, RevokedSessionTTL)
	}
	mr.FastForward(RevokedSessionTTL + time.Second)
	revoked, err := dl.IsRevoked(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if revoked {
		t.Error("entry still present after the access token lifetime")
	}
}

func TestRedisDenylist_RevokeSeveral(t *testing.T) {
	dl, _ := newDenylist(t)
	a, b := uuid.NewString(), uuid.NewString()
	if err := dl.Revoke(context.Background(), a, b); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{a, b} {
		if ok, err := dl.IsRevoked(context.Background(), sid); err != nil || !ok {
			t.Errorf("IsRevoked(%s) = %v, %v; want true", sid, ok, err)
		}
	}
	if err := dl.Revoke(context.Background()); err != nil {
		t.Errorf("Revoke with no sids: %v", err)
	}
}
