package middleware

import (
	"net/http"
	"slices"
	"testing"
)

func TestIsBodyValidator(t *testing.T) {
	reg := mustRegistry(t)
	if !IsBodyValidator(reg.ValidateBody("create_room.request")) {
		t.Error("ValidateBody middleware not recognized")
	}
	passthrough := func(next http.Handler) http.Handler { return next }
	if IsBodyValidator(passthrough) {
		t.Error("pass-through middleware recognized as a validator")
	}
	if IsBodyValidator(MaxBodySize(1024)) {
		t.Error("MaxBodySize recognized as a validator")
	}
}

func TestRoutesWithoutBodyValidation(t *testing.T) {
	reg := mustRegistry(t)
	validate := reg.ValidateBody("create_room.request")
	other := func(next http.Handler) http.Handler { return next }
	mws := func(m ...func(http.Handler) http.Handler) []func(http.Handler) http.Handler { return m }
	var routes RouteList
	for _, rt := range []Route{
		{Method: http.MethodGet, Pattern: "/rooms"},
		{Method: http.MethodPost, Pattern: "/rooms", Middlewares: mws(other, validate)},
		{Method: http.MethodPost, Pattern: "/rooms/{id}/start", Middlewares: mws(other)},
		{Method: http.MethodPut, Pattern: "/settings"},
		{Method: http.MethodPatch, Pattern: "/profile"},
		{Method: http.MethodDelete, Pattern: "/rooms/{id}"},
	} {
		if err := routes.Add(rt.Method, rt.Pattern, nil, rt.Middlewares...); err != nil {
			t.Fatal(err)
		}
	}
	bodiless := []string{"DELETE /rooms/{id}", "POST /gone", "POST /rooms"}

	missing, stale := RoutesWithoutBodyValidation(routes, bodiless)

	wantMissing := []string{"PATCH /profile", "POST /rooms/{id}/start", "PUT /settings"}
	if !slices.Equal(missing, wantMissing) {
		t.Errorf("missing = %v, want %v", missing, wantMissing)
	}
	// "POST /rooms" is validated, so excusing it is stale too.
	wantStale := []string{"POST /gone", "POST /rooms"}
	if !slices.Equal(stale, wantStale) {
		t.Errorf("stale = %v, want %v", stale, wantStale)
	}
}
