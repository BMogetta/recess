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
		// is a safe default (endpoint refuses everything).
		r.Post("/bot-login", h.HandleBotLogin)
	})
}
