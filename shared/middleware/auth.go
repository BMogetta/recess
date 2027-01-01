package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/recess/shared/logsafe"
)

// Role constants — used across all services for role comparisons.
// These mirror the player_role enum in Postgres but are decoupled from any
// store package so the middleware can be imported without DB dependencies.
const (
	RolePlayer  = "player"
	RoleManager = "manager"
	RoleOwner   = "owner"
)

const (
	CookieName        = "recess_session"
	RefreshCookieName = "recess_refresh"
	JWTTTL            = 15 * time.Minute
	RefreshTTL        = 7 * 24 * time.Hour
)

// Claims is the JWT payload shared across all services.
type Claims struct {
	PlayerID uuid.UUID `json:"pid"`
	Username string    `json:"usr"`
	Role     string    `json:"role"`
	// SessionID is the refresh token family (player_sessions row) the
	// token belongs to. It stays the same across refresh rotations, so
	// logout, bans, role changes and refresh token reuse can revoke every
	// access token of the family through the session denylist. Require
	// refuses a token without it.
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// ContextKey is the type for context keys to avoid collisions.
type contextKey int

const (
	keyPlayerID contextKey = iota
	keyUsername
	keyRole
	keySessionID
	keyTokenExpiry
)

// PlayerIDFromContext extracts the authenticated player's ID from the context.
func PlayerIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(keyPlayerID).(uuid.UUID)
	return id, ok
}

// UsernameFromContext extracts the authenticated player's username.
func UsernameFromContext(ctx context.Context) (string, bool) {
	u, ok := ctx.Value(keyUsername).(string)
	return u, ok
}

// RoleFromContext extracts the authenticated player's role.
func RoleFromContext(ctx context.Context) (string, bool) {
	r, ok := ctx.Value(keyRole).(string)
	return r, ok
}

// SessionIDFromContext returns the access token's session family (sid).
func SessionIDFromContext(ctx context.Context) (string, bool) {
	s, ok := ctx.Value(keySessionID).(string)
	return s, ok
}

// TokenExpiryFromContext returns when the access token expires. ws-gateway
// closes a socket at that time so it never outlives its token.
func TokenExpiryFromContext(ctx context.Context) (time.Time, bool) {
	t, ok := ctx.Value(keyTokenExpiry).(time.Time)
	return t, ok
}

// Require returns a chi-compatible middleware that validates the session
// cookie and injects player data into the context. Role comes from the JWT;
// the only lookup is the session denylist, so a revoked family (logout, ban,
// role change, refresh token reuse) is refused on the next request instead
// of when its access tokens expire. A denylist that cannot be read fails
// closed with 503. denylist may be nil only in tests. verifier must not be
// nil: Require panics at construction rather than serve without checks.
func Require(verifier *TokenVerifier, denylist SessionDenylist) func(http.Handler) http.Handler {
	if verifier == nil {
		panic("middleware: Require needs a token verifier")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(CookieName)
			if err != nil {
				slog.WarnContext(r.Context(), "auth: unauthorized", "method", r.Method, "path", logsafe.Value(r.URL.Path), "reason", "missing cookie")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			c, err := verifier.Verify(cookie.Value)
			if err != nil {
				if errors.Is(err, ErrTokenExpired) {
					writeAuthError(w, http.StatusUnauthorized, "token_expired")
					return
				}
				if errors.Is(err, ErrUnknownKey) {
					// A key retired by a rotation: refreshing gets a token
					// signed with the current key.
					slog.InfoContext(r.Context(), "auth: token signed with an unknown key", "method", r.Method, "path", logsafe.Value(r.URL.Path))
					writeAuthError(w, http.StatusUnauthorized, "token_expired")
					return
				}
				slog.WarnContext(r.Context(), "auth: unauthorized", "method", r.Method, "path", logsafe.Value(r.URL.Path), "reason", "invalid token")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if c.SessionID == "" {
				slog.WarnContext(r.Context(), "auth: unauthorized", "method", r.Method, "path", logsafe.Value(r.URL.Path), "reason", "token without sid")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if denylist != nil {
				revoked, err := denylist.IsRevoked(r.Context(), c.SessionID)
				if err != nil {
					slog.ErrorContext(r.Context(), "auth: session denylist unavailable", "path", logsafe.Value(r.URL.Path), "error", err)
					writeAuthError(w, http.StatusServiceUnavailable, "session_check_unavailable")
					return
				}
				if revoked {
					slog.WarnContext(r.Context(), "auth: unauthorized", "method", r.Method, "path", logsafe.Value(r.URL.Path), "reason", "session revoked")
					writeAuthError(w, http.StatusUnauthorized, "session_revoked")
					return
				}
			}

			ctx := context.WithValue(r.Context(), keyPlayerID, c.PlayerID)
			ctx = context.WithValue(ctx, keyUsername, c.Username)
			ctx = context.WithValue(ctx, keyRole, c.Role)
			ctx = context.WithValue(ctx, keySessionID, c.SessionID)
			if c.ExpiresAt != nil {
				ctx = context.WithValue(ctx, keyTokenExpiry, c.ExpiresAt.Time)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeAuthError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

// RequireRole returns a middleware that enforces a minimum role level.
// Hierarchy: player < manager < owner
func RequireRole(minimum string) func(http.Handler) http.Handler {
	rank := map[string]int{
		RolePlayer:  1,
		RoleManager: 2,
		RoleOwner:   3,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := RoleFromContext(r.Context())
			if !ok || rank[role] < rank[minimum] {
				slog.WarnContext(r.Context(), "auth: insufficient role", "method", r.Method, "path", logsafe.Value(r.URL.Path), "role", role, "required", minimum)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ContextWithPlayer injects player data into a context. Use in tests only.
func ContextWithPlayer(ctx context.Context, id uuid.UUID, username, role string) context.Context {
	ctx = context.WithValue(ctx, keyPlayerID, id)
	ctx = context.WithValue(ctx, keyUsername, username)
	ctx = context.WithValue(ctx, keyRole, role)
	return ctx
}

// ContextWithSession injects the session family and token expiry the way
// Require does. Use in tests only.
func ContextWithSession(ctx context.Context, sid string, expiresAt time.Time) context.Context {
	ctx = context.WithValue(ctx, keySessionID, sid)
	return context.WithValue(ctx, keyTokenExpiry, expiresAt)
}
