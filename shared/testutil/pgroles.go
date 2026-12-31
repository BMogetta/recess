package testutil

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ServiceRole is a service's Postgres group role, created and granted by
// 030_service_roles.up.sql and documented in shared/db/README.md.
type ServiceRole string

const (
	RoleGame         ServiceRole = "svc_game"
	RoleAuth         ServiceRole = "svc_auth"
	RoleUser         ServiceRole = "svc_user"
	RoleChat         ServiceRole = "svc_chat"
	RoleRating       ServiceRole = "svc_rating"
	RoleNotification ServiceRole = "svc_notification"
)

// ServiceRoles lists every service group role.
var ServiceRoles = []ServiceRole{RoleGame, RoleAuth, RoleUser, RoleChat, RoleRating, RoleNotification}

// insufficientPrivilege is the SQLSTATE Postgres returns for a missing grant.
const insufficientPrivilege = "42501"

// NewServiceDSN returns a connection string to the same database as dsn (a
// NewTestDB result whose migrations include 030_service_roles.up.sql) that
// logs in as a new login role whose only privilege is membership in role,
// the way a service connects in compose and in the cluster. Keep dsn for
// seeding and assertions that cross other services' tables. The login role
// is dropped when the test ends.
func NewServiceDSN(t *testing.T, dsn string, role ServiceRole) string {
	t.Helper()
	ctx := context.Background()

	srv, err := sharedPG()
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("testutil: parse dsn: %v", err)
	}

	login := fmt.Sprintf("%s_login_%d", role, dbSeq.Add(1))
	password := randomPassword(t)
	// Identifiers and a hex password: nothing here comes from test input
	// that needs a parameter, and DDL takes none.
	stmt := "CREATE ROLE " + pgx.Identifier{login}.Sanitize() +
		" LOGIN PASSWORD '" + password + "' IN ROLE " + pgx.Identifier{string(role)}.Sanitize()
	if _, err := srv.admin.Exec(ctx, stmt); err != nil {
		t.Fatalf("testutil: create login role for %s (is 030_service_roles applied?): %v", role, err)
	}
	t.Cleanup(func() {
		// A pool the test left open would keep the role in use.
		if _, err := srv.admin.Exec(context.Background(),
			"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = $1", login); err != nil {
			t.Logf("testutil: terminate sessions of %s: %v", login, err)
		}
		if _, err := srv.admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{login}.Sanitize()); err != nil {
			t.Logf("testutil: drop role %s: %v", login, err)
		}
	})

	u.User = url.UserPassword(login, password)
	return u.String()
}

// AssertPermissionDenied runs each statement on its own connection to dsn and
// fails the test unless Postgres refuses it for a missing privilege. Any
// other outcome, success or a different error, means the statement does not
// prove the role lacks access.
func AssertPermissionDenied(t *testing.T, dsn string, statements ...string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("testutil: connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	for _, stmt := range statements {
		_, err := conn.Exec(ctx, stmt)
		var pgErr *pgconn.PgError
		switch {
		case err == nil:
			t.Errorf("statement was allowed, want permission denied:\n  %s", oneLine(stmt))
		case !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege:
			t.Errorf("statement failed with %v, want permission denied (%s):\n  %s", err, insufficientPrivilege, oneLine(stmt))
		}
	}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
