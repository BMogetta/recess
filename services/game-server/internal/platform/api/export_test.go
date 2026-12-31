package api

import "net/http"

// IsRoleGate reports whether mw is a requireRole middleware, for the route
// tests in package api_test.
func IsRoleGate(mw func(http.Handler) http.Handler) bool {
	_, ok := mw(http.NotFoundHandler()).(roleGate)
	return ok
}
