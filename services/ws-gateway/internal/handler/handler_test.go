package handler

import (
	"net/http"
	"testing"
)

// With ALLOWED_ORIGINS unset the gateway used to accept every Origin, so any
// site could open a socket with the visitor's session cookie.
func TestCheckOrigin_UnsetRejectsCrossOrigin(t *testing.T) {
	for _, m := range []map[string]struct{}{nil, {}} {
		old := allowedOrigins
		allowedOrigins = m

		r, _ := http.NewRequest("GET", "http://recess.example.com/ws/players/x", nil)
		r.Header.Set("Origin", "https://evil.example.net")
		if checkOrigin(r) {
			t.Error("expected cross-origin handshake to be rejected when ALLOWED_ORIGINS is unset")
		}
		allowedOrigins = old
	}
}

func TestCheckOrigin_UnsetAcceptsSameOrigin(t *testing.T) {
	old := allowedOrigins
	allowedOrigins = nil
	defer func() { allowedOrigins = old }()

	r, _ := http.NewRequest("GET", "http://localhost:5173/ws/players/x", nil)
	r.Header.Set("Origin", "http://localhost:5173")
	if !checkOrigin(r) {
		t.Error("expected same-origin handshake to be accepted")
	}
	r.Header.Del("Origin")
	if !checkOrigin(r) {
		t.Error("expected a handshake without Origin (non-browser client) to be accepted")
	}
}

func TestCheckOrigin_Allowed(t *testing.T) {
	old := allowedOrigins
	allowedOrigins = map[string]struct{}{"https://ok.com": {}}
	defer func() { allowedOrigins = old }()

	r, _ := http.NewRequest("GET", "/ws", nil)
	r.Header.Set("Origin", "https://ok.com")
	if !checkOrigin(r) {
		t.Error("expected true for allowed origin")
	}
}

func TestCheckOrigin_Rejected(t *testing.T) {
	old := allowedOrigins
	allowedOrigins = map[string]struct{}{"https://ok.com": {}}
	defer func() { allowedOrigins = old }()

	r, _ := http.NewRequest("GET", "/ws", nil)
	r.Header.Set("Origin", "https://evil.com")
	if checkOrigin(r) {
		t.Error("expected false for non-allowed origin")
	}
}

func TestCheckOrigin_NoOriginHeader(t *testing.T) {
	old := allowedOrigins
	allowedOrigins = map[string]struct{}{"https://ok.com": {}}
	defer func() { allowedOrigins = old }()

	r, _ := http.NewRequest("GET", "/ws", nil)
	// No Origin header -> empty string not in map
	if checkOrigin(r) {
		t.Error("expected false when origin header is missing and allowedOrigins is set")
	}
}
