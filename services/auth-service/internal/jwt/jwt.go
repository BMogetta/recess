package jwt

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// Signer issues access tokens. It holds auth-service's Ed25519 private key,
// the only key in the system that can mint tokens; every other service
// verifies with the public key.
type Signer struct {
	key ed25519.PrivateKey
	kid string
}

// NewSigner returns a Signer for key. The tokens' kid header is the key's
// RFC 7638 thumbprint, the same one verifiers compute from their public keys.
func NewSigner(key ed25519.PrivateKey) (*Signer, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("signer: not an Ed25519 private key")
	}
	return &Signer{key: key, kid: middleware.KeyID(key.Public().(ed25519.PublicKey))}, nil
}

// KID is the kid header of the tokens the signer issues.
func (s *Signer) KID() string { return s.kid }

// PublicKey is the public half of the signing key.
func (s *Signer) PublicKey() ed25519.PublicKey { return s.key.Public().(ed25519.PublicKey) }

// Sign issues an EdDSA-signed access token for the given player.
// Role is embedded so downstream services don't need a DB call to authorize.
// Each token gets a unique jti (JWT ID) for traceability. sessionID is the
// refresh session the token belongs to (sid claim); uuid.Nil omits it.
func (s *Signer) Sign(playerID uuid.UUID, username, role string, sessionID uuid.UUID) (string, error) {
	now := time.Now()
	sid := ""
	if sessionID != uuid.Nil {
		sid = sessionID.String()
	}
	c := middleware.Claims{
		PlayerID:  playerID,
		Username:  username,
		Role:      role,
		SessionID: sid,
		RegisteredClaims: gojwt.RegisteredClaims{
			ID:        uuid.New().String(),
			IssuedAt:  gojwt.NewNumericDate(now),
			ExpiresAt: gojwt.NewNumericDate(now.Add(middleware.JWTTTL)),
		},
	}
	tok := gojwt.NewWithClaims(gojwt.SigningMethodEdDSA, c)
	tok.Header["kid"] = s.kid
	return tok.SignedString(s.key)
}

// SetSessionCookie writes the JWT as an HttpOnly session cookie.
//
// MaxAge deliberately tracks RefreshTTL, not JWTTTL: the cookie must outlive
// the JWT so that expired-token requests still reach the server with the
// cookie attached. The auth middleware then returns {"error":"token_expired"}
// and the frontend triggers a silent POST /auth/refresh that rotates the
// cookie. If MaxAge matched JWTTTL the browser would delete the cookie first,
// the server would see a missing-cookie request and return a bare 401 with
// no "token_expired" hint, and the refresh flow would never fire — silently
// logging the user out every JWTTTL window.
func SetSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(middleware.RefreshTTL.Seconds()),
	})
}

// ClearSessionCookie removes the session cookie.
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

// SetRefreshCookie writes the refresh token (session UUID) as an HttpOnly cookie.
// Path is restricted to /auth/refresh so the cookie is only sent on refresh requests.
func SetRefreshCookie(w http.ResponseWriter, sessionID string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.RefreshCookieName,
		Value:    sessionID,
		Path:     "/auth/refresh",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(middleware.RefreshTTL.Seconds()),
	})
}

// ClearRefreshCookie removes the refresh cookie.
func ClearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.RefreshCookieName,
		Value:    "",
		Path:     "/auth/refresh",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

// ClearAllCookies removes both session and refresh cookies.
func ClearAllCookies(w http.ResponseWriter) {
	ClearSessionCookie(w)
	ClearRefreshCookie(w)
}
