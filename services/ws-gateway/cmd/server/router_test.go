package main

import (
	"net/http"
	"testing"

	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	noopAuth := func(next http.Handler) http.Handler { return next }
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r := newRouter("ws-gateway-test", nil, ok, noopAuth, routeHandlers{presence: ok, room: ok, player: ok})
	profilingtest.AssertNotServed(t, r)
}
