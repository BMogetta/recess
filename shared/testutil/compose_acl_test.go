package testutil_test

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/recess/shared/testutil"
)

// The compose stack loads its ACL users from infra/redis/users.acl. These
// tests keep that file identical to the documented lines in
// shared/redis-keymap.md (which the ACL tests apply to a real server), and
// check that every compose service connects as its own user.

// repoRoot is the repository root, two levels above this package.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// composeACLUsers parses infra/redis/users.acl into the rules of each user.
func composeACLUsers(t *testing.T) map[string][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(repoRoot(t), "infra", "redis", "users.acl"))
	if err != nil {
		t.Fatalf("open compose ACL file: %v", err)
	}
	defer func() { _ = f.Close() }()

	users := map[string][]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "user" {
			t.Fatalf("users.acl:%d: not a user line: %q", n, line)
		}
		if _, dup := users[fields[1]]; dup {
			t.Fatalf("users.acl:%d: user %q is defined twice", n, fields[1])
		}
		users[fields[1]] = fields[2:]
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read compose ACL file: %v", err)
	}
	return users
}

func TestComposeACLFile_MatchesKeymap(t *testing.T) {
	documented := testutil.DocumentedACLUsers(t)
	compose := composeACLUsers(t)

	for user, rules := range documented {
		got, ok := compose[user]
		if !ok {
			t.Errorf("infra/redis/users.acl has no user %s (documented in shared/redis-keymap.md)", user)
			continue
		}
		if !slices.Equal(got, rules) {
			t.Errorf("infra/redis/users.acl user %s differs from shared/redis-keymap.md:\n compose: %s\n keymap:  %s",
				user, strings.Join(got, " "), strings.Join(rules, " "))
		}
	}
	for user, rules := range compose {
		if _, ok := documented[user]; ok {
			continue
		}
		switch user {
		case "default":
			// Disabled, with no password and no permissions.
			if !slices.Equal(rules, []string{"reset"}) {
				t.Errorf("default user must be `user default reset` (disabled), got %q", strings.Join(rules, " "))
			}
		case "admin":
			// The operators' user; its password comes from REDIS_PASSWORD.
			if !slices.Contains(rules, ">$PASSWORD") {
				t.Errorf("admin user must take its password from the environment (>$PASSWORD), got %q", strings.Join(rules, " "))
			}
		default:
			t.Errorf("infra/redis/users.acl defines user %s, which shared/redis-keymap.md does not document", user)
		}
	}
	if _, ok := compose["default"]; !ok {
		t.Error("infra/redis/users.acl must disable the default user (`user default reset`)")
	}
}

var (
	composeServiceLine = regexp.MustCompile(`^  ([a-z][a-z0-9-]*):\s*$`)
	composeRedisURL    = regexp.MustCompile(`REDIS_URL=redis://([^:@/]*):[^@]*@`)
)

func TestCompose_EachServiceConnectsAsItsOwnACLUser(t *testing.T) {
	documented := testutil.DocumentedACLUsers(t)
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "docker-compose*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no docker-compose files: %v", err)
	}
	seen := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		service := ""
		for i, line := range strings.Split(string(data), "\n") {
			if m := composeServiceLine.FindStringSubmatch(line); m != nil {
				service = m[1]
			}
			if !strings.Contains(line, "REDIS_URL=") {
				continue
			}
			seen++
			m := composeRedisURL.FindStringSubmatch(line)
			where := filepath.Base(file) + ":" + strconv.Itoa(i+1)
			switch {
			case m == nil || m[1] == "":
				t.Errorf("%s: %s REDIS_URL has no ACL user name", where, service)
			case m[1] != service:
				t.Errorf("%s: %s connects as ACL user %q, want its own user %q", where, service, m[1], service)
			case documented[m[1]] == nil:
				t.Errorf("%s: ACL user %q is not documented in shared/redis-keymap.md", where, m[1])
			}
		}
	}
	if seen == 0 {
		t.Fatal("no REDIS_URL in the compose files")
	}
}
