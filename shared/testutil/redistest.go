package testutil

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// NewTestRedis spins up an in-memory Redis (miniredis) and returns a connected
// client. The server is automatically closed when the test ends.
// The optional *miniredis.Miniredis is returned for tests that need to
// manipulate time (FastForward) or inspect keys directly.
//
// Use this for the common case (commands, simple Pub/Sub, sorted sets).
// For Redis Streams (XADD / XREADGROUP / XAUTOCLAIM) prefer
// NewTestRedisContainer — miniredis lags on Streams edge cases.
func NewTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, mr
}

// redisDatabases is how many logical databases the shared Redis container
// exposes. Each NewTestRedisContainer call takes the next unused index, and
// indexes are never reused, so this caps the calls per test binary.
const redisDatabases = 4096

// redisServer is the Redis container shared by every NewTestRedisContainer
// call in one test binary (one Go package).
type redisServer struct {
	container testcontainers.Container
	addr      string
}

var (
	redisOnce   sync.Once
	redisShared *redisServer
	redisErr    error
	// redisSeq starts at 0 and the first call gets DB 1: DB 0 is left to
	// clients built from the address alone, which would otherwise land in
	// some test's database.
	redisSeq atomic.Int64
)

// NewTestRedisContainer returns a client for a real server (redisImage, the
// Valkey build docker-compose.yml runs), selected on a logical database no
// other call in this test binary uses.
//
// All calls in one test binary share a single container, started on first
// use, so tests are isolated by database index instead of by server. A
// second client for the same test (asynq, for example) must use the same
// database: build it from both rdb.Options().Addr and rdb.Options().DB.
// Pub/Sub channels are server-wide and not isolated by database. The
// database is flushed when the test ends. Call Main from the package's
// TestMain to terminate the container when the package finishes.
//
// Use this when the test exercises commands that miniredis doesn't
// implement faithfully: Streams (XAUTOCLAIM in particular), Functions,
// or modules.
func NewTestRedisContainer(t *testing.T) *redis.Client {
	t.Helper()
	requireDocker(t)
	ctx := context.Background()

	srv, err := sharedRedis()
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}

	db := int(redisSeq.Add(1))
	if db >= redisDatabases {
		t.Fatalf("testutil: more than %d Redis test databases in one package", redisDatabases-1)
	}

	rdb := redis.NewClient(&redis.Options{Addr: srv.addr, DB: db})
	t.Cleanup(func() {
		if err := rdb.FlushDB(context.Background()).Err(); err != nil {
			t.Logf("testutil: flush redis db %d: %v", db, err)
		}
		_ = rdb.Close()
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("testutil: redis ping: %v", err)
	}
	return rdb
}

// redisImage is the Redis-compatible server image docker-compose.yml runs
// (Valkey 9), so tests hit the same server build as the local stack.
// TestRedisImageMatchesCompose keeps the two in step.
const redisImage = "valkey/valkey:9-alpine@sha256:63acba13b60aa26caba528dd1db935fc635607daf043cd49f76162187059784c"

func sharedRedis() (*redisServer, error) {
	redisOnce.Do(func() {
		redisShared, redisErr = startRedis(context.Background())
	})
	return redisShared, redisErr
}

func startRedis(ctx context.Context) (*redisServer, error) {
	req := testcontainers.ContainerRequest{
		Image:        redisImage,
		ExposedPorts: []string{"6379/tcp"},
		Cmd:          []string{"valkey-server", "--databases", strconv.Itoa(redisDatabases), "--save", "", "--appendonly", "no"},
		WaitingFor: wait.ForAll(
			wait.ForLog("Ready to accept connections"),
			wait.ForListeningPort("6379/tcp"),
		).WithDeadline(60 * time.Second),
	}
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		if container != nil {
			_ = container.Terminate(ctx)
		}
		return nil, fmt.Errorf("start redis container: %w", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("redis container host: %w", err)
	}
	port, err := mappedPort(ctx, container, "6379/tcp")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("redis container port: %w", err)
	}
	return &redisServer{container: container, addr: net.JoinHostPort(host, port)}, nil
}
