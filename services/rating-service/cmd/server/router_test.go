package main

import (
	"log/slog"
	"net/http"
	"testing"

	httphandler "github.com/recess/rating-service/internal/handler"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := newRouter("rating-service-test", nil, http.NotFoundHandler(), noopAuth,
		httphandler.New(nil, slog.Default(), nil))
	profilingtest.AssertNotServed(t, r)
}
