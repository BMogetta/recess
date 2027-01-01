package middleware

import (
	"net/http"
	"strings"
)

// Postgres text cannot hold a NUL character: a string with one fails the
// query, which a handler reports as a 500. Request text is checked here
// instead, so NUL is a 400 before any handler or store runs. ValidateBody
// checks JSON bodies (every key and string value, after decoding, so the
// escape "\u0000" counts); RejectNUL checks the URL path and query.

const nulMessage = "text must not contain a NUL character"

// RejectNUL answers 400 when the request's decoded URL path or any query
// key or value holds a NUL character.
func RejectNUL(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if urlHasNUL(r) {
			writeValidationError(w, http.StatusBadRequest, "validation failed", []string{nulMessage})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func urlHasNUL(r *http.Request) bool {
	if strings.ContainsRune(r.URL.Path, 0) {
		return true
	}
	if !strings.Contains(r.URL.RawQuery, "%00") && !strings.ContainsRune(r.URL.RawQuery, 0) {
		return false
	}
	for k, vs := range r.URL.Query() {
		if strings.ContainsRune(k, 0) {
			return true
		}
		for _, v := range vs {
			if strings.ContainsRune(v, 0) {
				return true
			}
		}
	}
	return false
}

// containsNUL reports whether a decoded JSON value holds a NUL character in
// any string or object key.
func containsNUL(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.ContainsRune(t, 0)
	case []any:
		for _, e := range t {
			if containsNUL(e) {
				return true
			}
		}
	case map[string]any:
		for k, e := range t {
			if strings.ContainsRune(k, 0) || containsNUL(e) {
				return true
			}
		}
	}
	return false
}
