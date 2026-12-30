package jwt

import (
	"errors"
	"net/http"
	"time"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
)

// SignToken issues a signed JWT for the given player.
// Role is embedded so downstream services don't need a DB call to authorize.
// Each token gets a unique jti (JWT ID) for traceability. sessionID is the
// refresh session the token belongs to (sid claim); uuid.Nil omits it.
func SignToken(secret []byte, playerID uuid.UUID, username, role string, sessionID uuid.UUID) (string, error) {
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
	return gojwt.NewWithClaims(gojwt.SigningMethodHS256, c).SignedString(secret)
}

// ParseIgnoringExpiry verifies the signature of a token this service issued
// and returns its claims even when it has expired. Logout uses it: a player
// idle past the 15 min access TTL must still be able to revoke their session.
// Only HS256 is accepted, as SignToken never issues anything else.
func ParseIgnoringExpiry(secret []byte, raw string) (*middleware.Claims, error) {
	c := &middleware.Claims{}
	tok, err := gojwt.ParseWithClaims(raw, c, func(*gojwt.Token) (any, error) {
		return secret, nil
	}, gojwt.WithValidMethods([]string{gojwt.SigningMethodHS256.Alg()}), gojwt.WithoutClaimsValidation())
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	return c, nil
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
