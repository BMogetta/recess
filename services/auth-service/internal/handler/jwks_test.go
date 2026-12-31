package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/recess/shared/middleware"
)

func TestJWKS_ServesPublicKeysOnly(t *testing.T) {
	h := newHandler(newMockStore())
	r := chi.NewRouter()
	h.Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, JWKSPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/jwk-set+json" {
		t.Errorf("Content-Type %q", ct)
	}
	var doc struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(doc.Keys))
	}
	k := doc.Keys[0]
	if k["kid"] != testKeys.Signer.KID() || k["alg"] != middleware.SigningAlg || k["kty"] != "OKP" {
		t.Errorf("key = %v", k)
	}
	if _, ok := k["d"]; ok {
		t.Error("JWKS carries a private key part")
	}
}

// Like bot-login, the JWKS answers 404 to anything that came through a proxy.
func TestJWKS_InternalOnly(t *testing.T) {
	h := newHandler(newMockStore())
	r := chi.NewRouter()
	h.Mount(r, func(next http.Handler) http.Handler { return next }, testSchemas(t))

	req := httptest.NewRequest(http.MethodGet, JWKSPath, nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("X-Internal-Only") != "refused" {
		t.Fatalf("proxied request: status %d", rec.Code)
	}
}
