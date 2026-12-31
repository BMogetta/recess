package middleware

import (
	"log/slog"
	"net/http"

	"github.com/recess/shared/featureflags"
	"github.com/recess/shared/logsafe"
)

// MaintenancePaths is the set of URL paths that always pass through, even
// when maintenance-mode is ON. Kubernetes/Traefik probe these and we don't
// want the cluster to mark the pod unhealthy (which would cascade: pod
// restart → more maintenance → more restarts).
var MaintenancePaths = map[string]struct{}{
	"/healthz": {},
	"/readyz":  {},
	"/metrics": {},
}

// Maintenance returns a middleware that serves 503 for mutating requests
// (POST/PUT/PATCH/DELETE) whenever the `maintenance-mode` flag is ON.
// Read-only verbs (GET/HEAD/OPTIONS) always pass — the UI needs to keep
// rendering state so users see the maintenance banner instead of a hard
// error.
//
// Accepts a Checker (nil-safe) so tests can pass a stub. When client is nil
// the flag defaults to false (never block) to keep services functional if
// Unleash is unreachable at boot.
//
// WithAdminExemption lets managers and owners through on admin and
// moderation routes; every other mutation stays blocked for everyone.
func Maintenance(flags featureflags.Checker, opts ...MaintenanceOption) func(http.Handler) http.Handler {
	var cfg maintenanceConfig
	for _, o := range opts {
		o(&cfg)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isMutation(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			if _, ok := MaintenancePaths[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}
			if flags != nil && flags.IsEnabled("maintenance-mode", false) {
				if cfg.exempt(r) {
					next.ServeHTTP(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"maintenance"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isMutation(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// MaintenanceOption configures Maintenance.
type MaintenanceOption func(*maintenanceConfig)

type maintenanceConfig struct {
	verifier     *TokenVerifier
	denylist     SessionDenylist
	isAdminRoute func(*http.Request) bool
}

// WithAdminExemption lets a manager or owner through maintenance mode on the
// routes isAdminRoute accepts (admin and moderation endpoints: bans, message
// hides, session force-close, broadcasts, report reviews). The role comes
// from the session cookie, verified like Require does, and the session
// denylist is honored: a revoked family, or a denylist that cannot be read,
// is not exempt. The handler's own role checks still run (user-service
// re-reads the role from the database). Gameplay and every other mutation
// stay blocked for everyone, admins included. A nil verifier disables the
// exemption.
func WithAdminExemption(verifier *TokenVerifier, denylist SessionDenylist, isAdminRoute func(*http.Request) bool) MaintenanceOption {
	return func(c *maintenanceConfig) {
		c.verifier = verifier
		c.denylist = denylist
		c.isAdminRoute = isAdminRoute
	}
}

func (c maintenanceConfig) exempt(r *http.Request) bool {
	if c.isAdminRoute == nil || c.verifier == nil || !c.isAdminRoute(r) {
		return false
	}
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}
	claims, err := c.verifier.Verify(cookie.Value)
	if err != nil || claims.SessionID == "" {
		return false
	}
	if roleRank[claims.Role] < roleRank[RoleManager] {
		return false
	}
	if c.denylist == nil {
		return false
	}
	revoked, err := c.denylist.IsRevoked(r.Context(), claims.SessionID)
	if err != nil {
		slog.ErrorContext(r.Context(), "maintenance: session denylist unavailable, no admin exemption", "path", logsafe.Value(r.URL.Path), "error", err)
		return false
	}
	return !revoked
}

// roleRank orders roles: player < manager < owner.
var roleRank = map[string]int{
	RolePlayer:  1,
	RoleManager: 2,
	RoleOwner:   3,
}
