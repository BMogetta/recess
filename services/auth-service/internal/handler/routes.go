package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Mount registers the /auth routes on r. authMW guards the routes that need
// a live access token.
func (h *Handler) Mount(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/auth", func(r chi.Router) {
		r.Get("/github", h.HandleGitHubLogin)
		r.Get("/github/callback", h.HandleGitHubCallback)
		r.Post("/refresh", h.HandleRefresh) // No auth middleware — access token may be expired
		r.Post("/logout", h.HandleLogout)   // Verifies the access token itself, expired or not
		r.With(authMW).Get("/me", h.HandleMe)
		r.With(authMW).Get("/me/capabilities", h.HandleCapabilities)

		if TestModeEnabled() {
			r.Get("/test-login", h.HandleTestLogin)
		}
		// Bot login is always mounted. The handler itself returns 401 when
		// BOT_SERVICE_SECRET is unset, so forgetting to configure the secret
		// is a safe default (endpoint refuses everything). It is internal:
		// Traefik does not route it and internalOnly refuses anything that
		// went through a proxy anyway.
		r.With(internalOnly).Post("/bot-login", h.HandleBotLogin)
	})
}

// internalOnly answers 404 to a request that went through a reverse proxy.
// Traefik always sets X-Forwarded-For on what it forwards, and a client
// cannot strip it, so a request carrying it (or the other forwarding
// headers) came from outside even if a route to the endpoint was published
// by mistake. bot-runner calls auth-service directly on the internal network
// and sends none of them.
func internalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, h := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip", "Forwarded"} {
			if r.Header.Get(h) != "" {
				// Lets test-routing.sh tell this refusal from a 404 that
				// never reached auth-service.
				w.Header().Set("X-Internal-Only", "refused")
				http.NotFound(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
