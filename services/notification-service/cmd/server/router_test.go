package main

import (
	"log/slog"
	"net/http"
	"testing"

	"github.com/recess/notification-service/internal/api"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	r := newRouter("notification-service-test", nil, http.NotFoundHandler(), noopAuth,
		api.New(nil, nil, nil, slog.Default()))
	profilingtest.AssertNotServed(t, r)
}
