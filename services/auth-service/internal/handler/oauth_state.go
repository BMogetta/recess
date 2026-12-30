package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

// oauthStateCookie carries the OAuth state and the PKCE code verifier from
// /auth/github to the callback. Its value is "state.verifier.issued.mac":
// the MAC (HMAC-SHA256 keyed by the OAuth state key, derived from
// AUTH_KEY_SEED with keys.OAuthStateLabel) makes the value tamper
// proof and issued (unix seconds) bounds its life server-side to
// oauthStateTTL, whatever the browser does with Max-Age. It does not bind
// the value to a browser: that is what the state comparison is for.
const oauthStateCookie = "oauth_state"

// oauthStateTTL is how long a sign-in may take between /auth/github and the
// callback.
const oauthStateTTL = 5 * time.Minute

var errBadOAuthState = errors.New("invalid oauth state cookie")

// newPKCEVerifier returns an RFC 7636 code verifier: 43 characters from the
// unreserved set (32 random bytes, base64url without padding).
func newPKCEVerifier() (string, error) {
	return randomToken()
}

// pkceChallenge is the S256 code challenge for verifier.
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func oauthStateMAC(key []byte, state, verifier, issued string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("recess oauth state\x00"))
	m.Write([]byte(state))
	m.Write([]byte{0})
	m.Write([]byte(verifier))
	m.Write([]byte{0})
	m.Write([]byte(issued))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func encodeOAuthState(key []byte, state, verifier string, now time.Time) string {
	issued := strconv.FormatInt(now.Unix(), 10)
	return state + "." + verifier + "." + issued + "." + oauthStateMAC(key, state, verifier, issued)
}

// decodeOAuthState verifies the cookie value and its age and returns its
// state and verifier. State and verifier are base64url, so they never
// contain a dot.
func decodeOAuthState(key []byte, value string, now time.Time) (state, verifier string, err error) {
	parts := strings.Split(value, ".")
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" {
		return "", "", errBadOAuthState
	}
	want := oauthStateMAC(key, parts[0], parts[1], parts[2])
	if !hmac.Equal([]byte(want), []byte(parts[3])) {
		return "", "", errBadOAuthState
	}
	issued, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", "", errBadOAuthState
	}
	if age := now.Sub(time.Unix(issued, 0)); age < -time.Minute || age > oauthStateTTL {
		return "", "", errBadOAuthState
	}
	return parts[0], parts[1], nil
}
