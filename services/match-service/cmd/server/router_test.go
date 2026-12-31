package main

import (
	"net/http"
	"testing"

	"github.com/recess/match-service/internal/api"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := newRouter("match-service-test", nil, http.NotFoundHandler(),
		api.NewRouter(nil, noopAuth, nil, nil, nil))
	profilingtest.AssertNotServed(t, r)
}
