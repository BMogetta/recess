package main

import (
	"net/http"
	"testing"

	"github.com/recess/game-server/internal/platform/api"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	router := api.NewRouter(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	profilingtest.AssertNotServed(t, newHandler(router, nil, nil, nil, nil, http.NotFoundHandler()))
}
