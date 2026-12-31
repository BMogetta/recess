package main

import (
	"net/http"
	"testing"

	"github.com/recess/services/chat-service/internal/api"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	router := api.NewRouter(nil, nil, noopAuth, nil, "chat-service-test", nil, nil, nil, nil, nil)
	profilingtest.AssertNotServed(t, newHandler(router, nil, nil, nil, http.NotFoundHandler()))
}
