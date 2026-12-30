package testutil

import (
	"context"
	"fmt"
	"os"
	"testing"
)

// Main runs the package's tests and then terminates the Postgres and Redis
// containers that NewTestDB and NewTestRedisContainer started, if any. Use it
// as the TestMain of every package that starts containers:
//
//	func TestMain(m *testing.M) { testutil.Main(m) }
//
// Without it the containers outlive the tests until the testcontainers
// reaper removes them.
func Main(m *testing.M) {
	code := m.Run()
	ctx := context.Background()
	if pgShared != nil {
		if err := pgShared.terminate(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "testutil: terminate postgres container: %v\n", err)
		}
	}
	if redisShared != nil {
		if err := redisShared.container.Terminate(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "testutil: terminate redis container: %v\n", err)
		}
	}
	if aclShared != nil {
		if err := aclShared.container.Terminate(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "testutil: terminate ACL redis container: %v\n", err)
		}
	}
	os.Exit(code)
}
