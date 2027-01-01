package db_test

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/recess/shared/testutil"
)

// appSchemas are the schemas the migrations create objects in.
var appSchemas = []string{"public", "users", "ratings", "admin"}

// grant is one privilege of one group role on one object; column is set for
// a column-level grant.
type grant struct {
	object, role, privilege, column string
}

// letterPrivileges maps the README's table letters to privilege names.
var letterPrivileges = map[rune]string{'S': "SELECT", 'I': "INSERT", 'U': "UPDATE", 'D': "DELETE"}

var columnGrant = regexp.MustCompile(`^U\(([a-z_ ]+)\)$`)

// documentedGrants parses the "### Grants" table of shared/db/README.md and
// returns every grant it lists plus every object it has a row for.
func documentedGrants(t *testing.T) (grants []grant, objects []string) {
	t.Helper()
	f, err := os.Open("README.md")
	if err != nil {
		t.Fatalf("open README.md: %v", err)
	}
	defer func() { _ = f.Close() }()

	var roles []string
	inSection := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") {
			inSection = line == "### Grants"
			continue
		}
		if !inSection || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		switch {
		case cells[0] == "Object":
			roles = cells[1:]
			continue
		case strings.HasPrefix(cells[0], "---"):
			continue
		}
		if roles == nil || len(cells) != len(roles)+1 {
			t.Fatalf("README.md grants row does not match the header: %q", line)
		}
		object := strings.Trim(cells[0], "`")
		if slices.Contains(objects, object) {
			t.Fatalf("README.md lists %s twice", object)
		}
		objects = append(objects, object)
		for i, cell := range cells[1:] {
			for _, tok := range strings.Fields(cell) {
				grants = append(grants, parseCell(t, object, roles[i], tok)...)
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	if len(objects) == 0 {
		t.Fatal("no grants table in README.md")
	}
	return grants, objects
}

func parseCell(t *testing.T, object, role, tok string) []grant {
	t.Helper()
	if tok == "USAGE" {
		return []grant{{object: object, role: role, privilege: "USAGE"}}
	}
	if m := columnGrant.FindStringSubmatch(tok); m != nil {
		var out []grant
		for _, col := range strings.Fields(m[1]) {
			out = append(out, grant{object: object, role: role, privilege: "UPDATE", column: col})
		}
		return out
	}
	var out []grant
	for _, r := range tok {
		p, ok := letterPrivileges[r]
		if !ok {
			t.Fatalf("README.md: unknown grant %q for %s on %s", tok, role, object)
		}
		out = append(out, grant{object: object, role: role, privilege: p})
	}
	return out
}

func roleNames() []string {
	out := make([]string, len(testutil.ServiceRoles))
	for i, r := range testutil.ServiceRoles {
		out[i] = string(r)
	}
	return out
}

func connectAll(t *testing.T) *pgx.Conn {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, testutil.NewTestDB(t, testutil.AllMigrations(t)...))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// TestServiceGrantsMatchREADME compares every table, sequence and column
// privilege granted to a service role with the README's table, both ways,
// and requires a row for every table and sequence of the app schemas.
func TestServiceGrantsMatchREADME(t *testing.T) {
	ctx := context.Background()
	conn := connectAll(t)
	documented, objects := documentedGrants(t)

	rows, err := conn.Query(ctx, `
		SELECT n.nspname || '.' || c.relname, g.grantee::regrole::text, g.privilege_type, ''
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL aclexplode(c.relacl) g
		WHERE n.nspname = ANY($1) AND g.grantee::regrole::text = ANY($2)
		UNION ALL
		SELECT n.nspname || '.' || c.relname, g.grantee::regrole::text, g.privilege_type, a.attname
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL aclexplode(a.attacl) g
		WHERE n.nspname = ANY($1) AND g.grantee::regrole::text = ANY($2)`,
		appSchemas, roleNames())
	if err != nil {
		t.Fatalf("query grants: %v", err)
	}
	actual, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (grant, error) {
		var g grant
		err := r.Scan(&g.object, &g.role, &g.privilege, &g.column)
		return g, err
	})
	if err != nil {
		t.Fatalf("collect grants: %v", err)
	}

	for _, g := range actual {
		if !slices.Contains(documented, g) {
			t.Errorf("granted but not in README.md: %s %s%s to %s", g.privilege, g.object, columnSuffix(g), g.role)
		}
	}
	for _, g := range documented {
		if !slices.Contains(actual, g) {
			t.Errorf("in README.md but not granted: %s %s%s to %s", g.privilege, g.object, columnSuffix(g), g.role)
		}
	}

	var all []string
	rows, err = conn.Query(ctx, `
		SELECT n.nspname || '.' || c.relname
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = ANY($1) AND c.relkind IN ('r', 'p', 'v', 'm', 'S')
		  AND NOT (n.nspname = 'public' AND c.relname = 'schema_migrations')`, appSchemas)
	if err != nil {
		t.Fatalf("query objects: %v", err)
	}
	if all, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		t.Fatalf("collect objects: %v", err)
	}
	for _, o := range all {
		if !slices.Contains(objects, o) {
			t.Errorf("%s has no row in README.md's grants table: add one (empty if no service uses it)", o)
		}
	}
	for _, o := range objects {
		if !slices.Contains(all, o) {
			t.Errorf("README.md lists %s, which the migrations do not create", o)
		}
	}
}

func columnSuffix(g grant) string {
	if g.column == "" {
		return ""
	}
	return "(" + g.column + ")"
}

// TestServiceRolesOwnNothing checks the group roles are plain NOLOGIN roles
// with no attributes, no memberships, no objects and no CREATE anywhere, and
// that the documented schemas are the only ones each can use.
func TestServiceRolesOwnNothing(t *testing.T) {
	ctx := context.Background()
	conn := connectAll(t)

	for _, role := range roleNames() {
		var login, super, createRole, createDB, replication, bypassRLS bool
		err := conn.QueryRow(ctx, `
			SELECT rolcanlogin, rolsuper, rolcreaterole, rolcreatedb, rolreplication, rolbypassrls
			FROM pg_roles WHERE rolname = $1`, role).
			Scan(&login, &super, &createRole, &createDB, &replication, &bypassRLS)
		if err != nil {
			t.Fatalf("read role %s: %v", role, err)
		}
		if login || super || createRole || createDB || replication || bypassRLS {
			t.Errorf("%s has attributes: login=%v super=%v createrole=%v createdb=%v replication=%v bypassrls=%v",
				role, login, super, createRole, createDB, replication, bypassRLS)
		}

		var memberOf, owned int
		if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM pg_auth_members WHERE member = $1::regrole`, role).Scan(&memberOf); err != nil {
			t.Fatalf("memberships of %s: %v", role, err)
		}
		if memberOf != 0 {
			t.Errorf("%s is a member of %d roles, want none", role, memberOf)
		}
		if err := conn.QueryRow(ctx, `
			SELECT (SELECT COUNT(*) FROM pg_class WHERE relowner = $1::regrole)
			     + (SELECT COUNT(*) FROM pg_namespace WHERE nspowner = $1::regrole)
			     + (SELECT COUNT(*) FROM pg_type WHERE typowner = $1::regrole)
			     + (SELECT COUNT(*) FROM pg_proc WHERE proowner = $1::regrole)`, role).Scan(&owned); err != nil {
			t.Fatalf("objects of %s: %v", role, err)
		}
		if owned != 0 {
			t.Errorf("%s owns %d objects, want none", role, owned)
		}

		for _, schema := range appSchemas {
			var create bool
			if err := conn.QueryRow(ctx, `SELECT has_schema_privilege($1, $2, 'CREATE')`, role, schema).Scan(&create); err != nil {
				t.Fatalf("schema privilege: %v", err)
			}
			if create {
				t.Errorf("%s can create objects in schema %s", role, schema)
			}
		}
		var dbCreate bool
		if err := conn.QueryRow(ctx, `SELECT has_database_privilege($1, current_database(), 'CREATE')`, role).Scan(&dbCreate); err != nil {
			t.Fatalf("database privilege: %v", err)
		}
		if dbCreate {
			t.Errorf("%s can create schemas in the database", role)
		}
	}

	wantSchemas := map[string][]string{
		"svc_game":         {"public"},
		"svc_auth":         {"public", "users"},
		"svc_user":         {"admin", "public", "users"},
		"svc_chat":         {"public"},
		"svc_rating":       {"public", "ratings"},
		"svc_notification": {"public"},
	}
	for role, want := range wantSchemas {
		rows, err := conn.Query(ctx, `
			SELECT nspname FROM pg_namespace
			WHERE nspname = ANY($2) AND has_schema_privilege($1, oid, 'USAGE')
			ORDER BY nspname`, role, appSchemas)
		if err != nil {
			t.Fatalf("schemas of %s: %v", role, err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("collect schemas of %s: %v", role, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s can use schemas %v, want %v", role, got, want)
		}
	}
}

// TestServiceRolesCannotReachOtherSchemas logs in as each role and reads one
// table of every schema it has no access to.
func TestServiceRolesCannotReachOtherSchemas(t *testing.T) {
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	probe := map[string]string{
		"users":   "SELECT 1 FROM users.friendships LIMIT 1",
		"ratings": "SELECT 1 FROM ratings.ratings LIMIT 1",
		"admin":   "SELECT 1 FROM admin.audit_logs LIMIT 1",
	}
	allowed := map[testutil.ServiceRole][]string{
		testutil.RoleAuth:   {"users"},
		testutil.RoleUser:   {"users", "admin"},
		testutil.RoleRating: {"ratings"},
	}
	for _, role := range testutil.ServiceRoles {
		roleDSN := testutil.NewServiceDSN(t, dsn, role)
		var denied []string
		for schema, stmt := range probe {
			if !slices.Contains(allowed[role], schema) {
				denied = append(denied, stmt)
			}
		}
		testutil.AssertPermissionDenied(t, roleDSN, denied...)
	}
}

// TestServiceRolesConnectWithoutPublicConnect revokes CONNECT from PUBLIC,
// as the cluster's Postgres operator creates the database, and checks the
// service logins are refused until 038_service_roles_connect grants it to
// their group roles. A database created from a template starts with the
// default privileges, so the migration runs again on this one.
func TestServiceRolesConnectWithoutPublicConnect(t *testing.T) {
	ctx := context.Background()
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })

	var database string
	if err := admin.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatalf("current database: %v", err)
	}
	if _, err := admin.Exec(ctx, "REVOKE CONNECT ON DATABASE "+pgx.Identifier{database}.Sanitize()+" FROM PUBLIC"); err != nil {
		t.Fatalf("revoke connect: %v", err)
	}

	logins := make(map[testutil.ServiceRole]string, len(testutil.ServiceRoles))
	for _, role := range testutil.ServiceRoles {
		logins[role] = testutil.NewServiceDSN(t, dsn, role)
	}
	for role, login := range logins {
		conn, err := pgx.Connect(ctx, login)
		var pgErr *pgconn.PgError
		switch {
		case err == nil:
			_ = conn.Close(ctx)
			t.Errorf("%s connected without CONNECT on the database", role)
		case !errors.As(err, &pgErr) || pgErr.Code != "42501":
			t.Errorf("%s: connect failed with %v, want permission denied", role, err)
		}
	}

	migration, err := os.ReadFile(filepath.Join("migrations", "038_service_roles_connect.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, string(migration)); err != nil {
		t.Fatalf("apply 038_service_roles_connect: %v", err)
	}
	for role, login := range logins {
		conn, err := pgx.Connect(ctx, login)
		if err != nil {
			t.Errorf("%s cannot connect after the grant: %v", role, err)
			continue
		}
		var one int
		if err := conn.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
			t.Errorf("%s: %v", role, err)
		}
		_ = conn.Close(ctx)
	}
}
