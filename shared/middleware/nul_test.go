package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRejectNUL(t *testing.T) {
	h := RejectNUL(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		target string
		want   int
	}{
		{"/api/v1/players?username=bob", http.StatusNoContent},
		{"/api/v1/players?q=a%20b&limit=10", http.StatusNoContent},
		{"/api/v1/players?username=b%00ob", http.StatusBadRequest},
		{"/api/v1/players?us%00er=bob", http.StatusBadRequest},
		{"/api/v1/players/a%00b", http.StatusBadRequest},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, c.target, nil))
		if rec.Code != c.want {
			t.Errorf("GET %s: status %d, want %d", c.target, rec.Code, c.want)
		}
		if c.want == http.StatusBadRequest && !strings.Contains(rec.Body.String(), nulMessage) {
			t.Errorf("GET %s: body %q does not name the NUL character", c.target, rec.Body.String())
		}
	}
}

func TestValidateBodyRejectsNUL(t *testing.T) {
	reg, err := NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// Any schema works: the NUL check runs before the schema.
	var name string
	for n := range reg.compiled {
		if strings.HasSuffix(n, ".request") {
			name = n
			break
		}
	}
	h := reg.ValidateBody(name)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	bodies := []string{
		`{"text":"a\u0000b"}`,
		`{"a\u0000":"b"}`,
		`{"list":[1,{"deep":["x\u0000"]}]}`,
	}
	for _, b := range bodies {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(b)))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), nulMessage) {
			t.Errorf("body %s: status %d %q, want 400 naming the NUL character", b, rec.Code, rec.Body.String())
		}
	}
}

func TestContainsNUL(t *testing.T) {
	if containsNUL(map[string]any{"a": []any{"b", 1.0, true, nil, map[string]any{"c": "d"}}}) {
		t.Error("clean value reported as holding NUL")
	}
	if !containsNUL([]any{"ok", "n\x00"}) {
		t.Error("NUL in an array string not found")
	}
}
