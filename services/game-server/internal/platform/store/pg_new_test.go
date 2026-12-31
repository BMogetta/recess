package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/recess/game-server/internal/platform/store"
)

// A malformed connection string fails without echoing it, so the password
// never reaches a log line.
func TestNew_BadURLDoesNotLeakCredential(t *testing.T) {
	_, err := store.New(context.Background(), "postgres://svc:hunter2@%zz/recess")
	if err == nil {
		t.Fatal("New accepted a malformed connection string")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("error leaks the password: %v", err)
	}
}
