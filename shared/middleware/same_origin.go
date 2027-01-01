package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	apierrors "github.com/recess/shared/errors"
	"github.com/recess/shared/logsafe"
)

// SameOrigin refuses state-changing requests sent by a page on another
// origin. Session cookies are SameSite=Lax, which stops other sites but not
// sibling subdomains of the app's domain (grafana., unleash.): those are
// same-site, so a page there could post with the player's cookie. The check:
//
//   - GET, HEAD and OPTIONS pass: they change nothing.
//   - Sec-Fetch-Site "same-origin" or "none" (typed URL, bookmark) passes.
//   - Otherwise an Origin header decides: it passes when its host equals the
//     Host the request was sent to, or when the whole origin is listed in
//     allowed (ALLOWED_ORIGINS, see config.AllowedOrigins). "null" and any
//     other Origin are refused.
//   - A request with Sec-Fetch-Site (same-site or cross-site) and no Origin
//     is refused.
//   - A request with neither header passes. Browsers send Origin on every
//     cross-origin request that is not GET or HEAD, so only non-browser
//     clients lack both (bot-runner, curl, Playwright API request contexts,
//     server-to-server tools); they cannot ride a visitor's cookie.
//
// The host comparison ignores the scheme: TLS ends at the proxy in front of
// the service, so the request's own scheme is not the one the browser used.
// An origin on the same host is same-origin in every way an attacker could
// use. Local play over a LAN address needs no configuration: the browser
// calls the host it loaded the page from.
//
// Refusals answer 403 with the shared error shape.
func SameOrigin(allowed map[string]struct{}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if crossOriginAllowed(r, allowed) {
				next.ServeHTTP(w, r)
				return
			}
			slog.WarnContext(r.Context(), "same-origin: refused cross-site request",
				"method", r.Method,
				"path", logsafe.Value(r.URL.Path),
				"origin", logsafe.Value(r.Header.Get("Origin")),
				"sec_fetch_site", logsafe.Value(r.Header.Get("Sec-Fetch-Site")))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": apierrors.Forbidden})
		})
	}
}

func crossOriginAllowed(r *http.Request, allowed map[string]struct{}) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	site := r.Header.Get("Sec-Fetch-Site")
	if site == "same-origin" || site == "none" {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return site == ""
	}
	if _, ok := allowed[origin]; ok {
		return true
	}
	if origin == "null" {
		return false
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}
