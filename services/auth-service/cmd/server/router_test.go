package main

import (
	"net/http"
	"testing"

	"github.com/recess/auth-service/internal/handler"
	sharedmw "github.com/recess/shared/middleware"
	"github.com/recess/shared/profiling/profilingtest"
)

func TestMainRouterDoesNotServePprof(t *testing.T) {
	schemas, err := sharedmw.NewSchemaRegistry()
	if err != nil {
		t.Fatal(err)
	}
	noopAuth := func(next http.Handler) http.Handler { return next }
	h := handler.New(nil, nil, "", "", handler.Keys{}, false, nil)
	r := newRouter("auth-service-test", h, noopAuth, schemas, http.NotFoundHandler())
	profilingtest.AssertNotServed(t, r)
}
