package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/shared/middleware"
	"github.com/recess/shared/testutil"
)

// The capabilities response is validated against its schema from the real
// handler, for each role with the devtools flag on and off.
func TestResponses_MatchSchemas(t *testing.T) {
	for _, on := range []bool{true, false} {
		h := newHandlerWithFlags(newMockStore(), stubFlags{enabled: map[string]bool{"devtools-for-admins": on}})
		for _, role := range []string{middleware.RolePlayer, middleware.RoleManager, middleware.RoleOwner} {
			rec := httptest.NewRecorder()
			h.HandleCapabilities(rec, withAuth(httptest.NewRequest(http.MethodGet, "/auth/me/capabilities", nil), uuid.New(), role))
			testutil.CheckResponseSchema(t, "get_me_capabilities.response", rec)
		}
	}
}
