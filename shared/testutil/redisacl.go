package testutil

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// aclPasswordPlaceholder is the password token in the documented ACL lines.
// Operators replace it with the user's secret; tests with a random one.
const aclPasswordPlaceholder = ">$PASSWORD"

// aclAdminUser is the unrestricted user the tests seed data and read the
// ACL log with. The ACL server runs with the default user disabled, as the
// stack does, so a client that connects without a user name (an Asynq
// connection built from the address and password only) is refused instead
// of silently running with full access.
const aclAdminUser = "acl-test-admin"

// redisKeymapPath returns the absolute path to shared/redis-keymap.md, the
// file that documents the per-service ACL users.
func redisKeymapPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "redis-keymap.md")
}

// DocumentedACLUsers parses the "ACL users" section of shared/redis-keymap.md
// and returns each documented `ACL SETUSER` line, keyed by user name, as the
// arguments that follow the user name.
func DocumentedACLUsers(t testing.TB) map[string][]string {
	t.Helper()
	f, err := os.Open(redisKeymapPath())
	if err != nil {
		t.Fatalf("testutil: open redis keymap: %v", err)
	}
	defer func() { _ = f.Close() }()

	users := map[string][]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 || fields[0] != "ACL" || fields[1] != "SETUSER" {
			continue
		}
		if _, dup := users[fields[2]]; dup {
			t.Fatalf("testutil: ACL user %q is documented twice", fields[2])
		}
		users[fields[2]] = fields[3:]
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("testutil: read redis keymap: %v", err)
	}
	if len(users) == 0 {
		t.Fatal("testutil: no ACL SETUSER lines in shared/redis-keymap.md")
	}
	return users
}

// ACLRedis is a connection to the ACL test server as one documented user.
type ACLRedis struct {
	// User is the ACL user name, Password its generated password.
	User     string
	Password string
	// Addr is the server address.
	Addr string
	// Admin is a client authenticated as an unrestricted test user, for
	// seeding data and reading the ACL log. The default user is disabled.
	Admin *redis.Client
}

var (
	aclOnce   sync.Once
	aclShared *redisServer
	aclErr    error
)

// NewACLRedis creates the documented ACL user on a server (redisImage)
// reserved for ACL tests and returns its connection details. The server is
// shared by every call in one test binary and runs on database 0, the
// database the services use, so the documented line is applied exactly as
// written (no SELECT). Each call flushes the server, deletes the users of
// earlier calls and resets the ACL log, so ACL tests in one package must not
// run in parallel. Call Main from TestMain to stop the container.
func NewACLRedis(t *testing.T, user string) *ACLRedis {
	t.Helper()
	requireDocker(t)
	ctx := context.Background()

	aclOnce.Do(func() { aclShared, aclErr = startACLRedis(ctx) })
	if aclErr != nil {
		t.Fatalf("testutil: %v", aclErr)
	}

	// The admin user is nopass, but go-redis only authenticates when a
	// password is set: any value logs in.
	admin := redis.NewClient(&redis.Options{Addr: aclShared.addr, Username: aclAdminUser, Password: "admin"})
	t.Cleanup(func() { _ = admin.Close() })
	resetACLServer(ctx, t, admin)
	return setDocumentedUser(t, admin, aclShared.addr, user)
}

// URL returns the user's connection URL in the REDIS_URL form the services
// read (redis://<user>:<password>@host:port).
func (a *ACLRedis) URL() string {
	return (&url.URL{Scheme: "redis", User: url.UserPassword(a.User, a.Password), Host: a.Addr}).String()
}

// Options returns the go-redis options the services build from that URL
// (redis.ParseURL of REDIS_URL), so a test can derive other connections,
// Asynq's among them, the way the service code does.
func (a *ACLRedis) Options() *redis.Options {
	o, err := redis.ParseURL(a.URL())
	if err != nil {
		panic(fmt.Sprintf("testutil: parse ACL URL: %v", err))
	}
	return o
}

// Client returns a go-redis client authenticated as the ACL user, closed
// when the test ends.
func (a *ACLRedis) Client(t *testing.T) *redis.Client {
	t.Helper()
	c := redis.NewClient(&redis.Options{Addr: a.Addr, Username: a.User, Password: a.Password})
	t.Cleanup(func() { _ = c.Close() })
	if err := c.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("testutil: ping as %s: %v", a.User, err)
	}
	return c
}

// AddUser creates a second documented user on the same server, for flows
// that cross services (a producer and a consumer of one stream or queue).
func (a *ACLRedis) AddUser(t *testing.T, user string) *ACLRedis {
	t.Helper()
	return setDocumentedUser(t, a.Admin, a.Addr, user)
}

// setDocumentedUser applies the documented ACL line of user with a random
// password in place of the placeholder.
func setDocumentedUser(t *testing.T, admin *redis.Client, addr, user string) *ACLRedis {
	t.Helper()
	rules, ok := DocumentedACLUsers(t)[user]
	if !ok {
		t.Fatalf("testutil: no documented ACL user %q in shared/redis-keymap.md", user)
	}
	password := randomPassword(t)
	args := make([]string, 0, len(rules))
	replaced := false
	for _, r := range rules {
		if r == aclPasswordPlaceholder {
			r = ">" + password
			replaced = true
		}
		args = append(args, r)
	}
	if !replaced {
		t.Fatalf("testutil: ACL line for %q has no %s token", user, aclPasswordPlaceholder)
	}
	if err := admin.ACLSetUser(context.Background(), user, args...).Err(); err != nil {
		t.Fatalf("testutil: ACL SETUSER %s: %v", user, err)
	}
	return &ACLRedis{User: user, Password: password, Addr: addr, Admin: admin}
}

// Denials returns the ACL log entries of this user: every command, key or
// channel the server refused, including refusals the caller ignored and
// commands run inside scripts.
func (a *ACLRedis) Denials(t *testing.T) []string {
	t.Helper()
	entries, err := a.Admin.ACLLog(context.Background(), 1000).Result()
	if err != nil {
		t.Fatalf("testutil: ACL LOG: %v", err)
	}
	var out []string
	for _, e := range entries {
		if e.Username != a.User {
			continue
		}
		out = append(out, fmt.Sprintf("reason=%s context=%s object=%s count=%d", e.Reason, e.Context, e.Object, e.Count))
	}
	return out
}

// AssertNoDenials fails the test if the server refused anything to this user.
func (a *ACLRedis) AssertNoDenials(t *testing.T) {
	t.Helper()
	for _, d := range a.Denials(t) {
		t.Errorf("ACL user %s was denied: %s", a.User, d)
	}
}

// resetACLServer leaves the server with only the default (disabled) and
// admin users, no keys and an empty ACL log.
func resetACLServer(ctx context.Context, t *testing.T, admin *redis.Client) {
	t.Helper()
	users, err := admin.ACLUsers(ctx).Result()
	if err != nil {
		t.Fatalf("testutil: ACL USERS: %v", err)
	}
	for _, u := range users {
		if u == "default" || u == aclAdminUser {
			continue
		}
		if err := admin.ACLDelUser(ctx, u).Err(); err != nil {
			t.Fatalf("testutil: ACL DELUSER %s: %v", u, err)
		}
	}
	if err := admin.FlushAll(ctx).Err(); err != nil {
		t.Fatalf("testutil: FLUSHALL: %v", err)
	}
	if err := admin.ACLLogReset(ctx).Err(); err != nil {
		t.Fatalf("testutil: ACL LOG RESET: %v", err)
	}
}

func randomPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("testutil: random password: %v", err)
	}
	return hex.EncodeToString(b)
}

func startACLRedis(ctx context.Context) (*redisServer, error) {
	req := testcontainers.ContainerRequest{
		Image:        redisImage,
		ExposedPorts: []string{"6379/tcp"},
		// acllog-max-len well above what one test produces, so no denial is
		// dropped before Denials reads the log. The default user is off and
		// the admin user takes any password (nopass).
		Cmd: []string{
			"valkey-server", "--save", "", "--appendonly", "no", "--acllog-max-len", "1000",
			"--user", "default", "off",
			"--user", aclAdminUser, "on", "nopass", "~*", "&*", "+@all",
		},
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
		return nil, fmt.Errorf("start ACL redis container: %w", err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("ACL redis container host: %w", err)
	}
	port, err := mappedPort(ctx, container, "6379/tcp")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("ACL redis container port: %w", err)
	}
	return &redisServer{container: container, addr: net.JoinHostPort(host, port)}, nil
}
