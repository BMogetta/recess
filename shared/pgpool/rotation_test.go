package pgpool_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/pgpool"
	"github.com/recess/shared/testutil"
)

// writeDSN replaces the credential file the way a Secret volume does: the
// new content appears at once, never half written.
func writeDSN(t *testing.T, path, dsn string) {
	t.Helper()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(dsn+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

func currentUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var user string
	if err := pool.QueryRow(context.Background(), "SELECT current_user").Scan(&user); err != nil {
		t.Fatalf("query as pool user: %v", err)
	}
	return user
}

func userOf(t *testing.T, dsn string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Username()
}

func adminExec(t *testing.T, dsn, sql string) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// A credential rotated into the file while the pool runs is used by every
// connection opened afterwards: first a new login role (how the secrets
// manager issues credentials), then a new password for the same role, with
// the old one revoked.
func TestWithDSNFile_RotatedCredentialUsedByNewConnections(t *testing.T) {
	ctx := context.Background()
	admin := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	first := testutil.NewServiceDSN(t, admin, testutil.RoleGame)
	second := testutil.NewServiceDSN(t, admin, testutil.RoleGame)

	path := filepath.Join(t.TempDir(), "database-url")
	writeDSN(t, path, first)
	pool, err := pgpool.New(ctx, first, pgpool.WithDSNFile(path))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(pool.Close)
	if got := currentUser(t, pool); got != userOf(t, first) {
		t.Fatalf("before rotation: connected as %s, want %s", got, userOf(t, first))
	}

	// New login role. Reset closes the open connections, so the next query
	// needs a new one.
	writeDSN(t, path, second)
	pool.Reset()
	if got := currentUser(t, pool); got != userOf(t, second) {
		t.Fatalf("after new role: connected as %s, want %s", got, userOf(t, second))
	}

	// Same role, new password; the old password stops working.
	u, err := url.Parse(second)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(u.User.Username(), "rotated-password")
	adminExec(t, admin, `ALTER ROLE `+pgx.Identifier{u.User.Username()}.Sanitize()+` PASSWORD 'rotated-password'`)
	pool.Reset()
	if err := pool.Ping(ctx); err == nil {
		t.Fatal("new connection with the old password in the file succeeded")
	}
	writeDSN(t, path, u.String())
	pool.Reset()
	if got := currentUser(t, pool); got != userOf(t, second) {
		t.Fatalf("after new password: connected as %s, want %s", got, userOf(t, second))
	}
}

// Without the option the pool keeps logging in with the credential it was
// created with: the baseline the rotation test above differs from.
func TestNew_WithoutDSNFileKeepsCredential(t *testing.T) {
	ctx := context.Background()
	admin := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	dsn := testutil.NewServiceDSN(t, admin, testutil.RoleGame)

	pool, err := pgpool.New(ctx, dsn, pgpool.WithDSNFile(""))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(pool.Close)
	adminExec(t, admin, `ALTER ROLE `+pgx.Identifier{userOf(t, dsn)}.Sanitize()+` PASSWORD 'changed'`)
	pool.Reset()
	if err := pool.Ping(ctx); err == nil {
		t.Fatal("ping with the old password succeeded; want an authentication failure")
	}
}

// An unreadable or invalid file fails the new connection with an error that
// names the file and never the credential.
func TestWithDSNFile_BadFileFailsWithoutLeakingCredential(t *testing.T) {
	ctx := context.Background()
	admin := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	dsn := testutil.NewServiceDSN(t, admin, testutil.RoleGame)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()

	path := filepath.Join(t.TempDir(), "database-url")
	writeDSN(t, path, dsn)
	pool, err := pgpool.New(ctx, dsn, pgpool.WithDSNFile(path))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	t.Cleanup(pool.Close)

	for name, content := range map[string]string{
		"empty":   "",
		"invalid": "postgres://" + u.User.Username() + ":" + password + "@%zz/recess",
	} {
		t.Run(name, func(t *testing.T) {
			writeDSN(t, path, content)
			pool.Reset()
			err := pool.Ping(ctx)
			if err == nil {
				t.Fatal("ping succeeded with a bad credential file")
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error does not name the file: %v", err)
			}
			if strings.Contains(err.Error(), password) {
				t.Errorf("error leaks the password: %v", err)
			}
		})
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	if err := pool.Ping(ctx); err == nil || !strings.Contains(err.Error(), "read database url file") {
		t.Fatalf("missing file: got %v, want a read error", err)
	}
}

// WithDSNFile keeps a BeforeConnect hook set before it: the earlier hook runs
// first and its error fails the connection before the file is read.
func TestWithDSNFile_ChainsEarlierBeforeConnect(t *testing.T) {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig("postgres://old:old@localhost:5432/recess")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "database-url")
	writeDSN(t, path, "postgres://new:secret@localhost:5432/recess")

	errHook := errors.New("earlier hook failed")
	var calls int
	var fail bool
	cfg.BeforeConnect = func(context.Context, *pgx.ConnConfig) error {
		calls++
		if fail {
			return errHook
		}
		return nil
	}
	pgpool.WithDSNFile(path)(cfg)

	cc := cfg.ConnConfig.Copy()
	if err := cfg.BeforeConnect(ctx, cc); err != nil {
		t.Fatalf("before connect: %v", err)
	}
	if calls != 1 || cc.User != "new" || cc.Password != "secret" {
		t.Errorf("calls=%d user=%q: want the earlier hook run and the file's credential", calls, cc.User)
	}

	fail = true
	cc = cfg.ConnConfig.Copy()
	if err := cfg.BeforeConnect(ctx, cc); !errors.Is(err, errHook) {
		t.Errorf("before connect = %v, want the earlier hook's error", err)
	}
	if cc.User != "old" {
		t.Errorf("user = %q, want the file left unread after the earlier hook failed", cc.User)
	}
}

// An empty path leaves the config untouched.
func TestWithDSNFile_EmptyPathDoesNothing(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://u:p@localhost:5432/recess")
	if err != nil {
		t.Fatal(err)
	}
	pgpool.WithDSNFile("")(cfg)
	if cfg.BeforeConnect != nil {
		t.Error("empty path set a BeforeConnect hook")
	}
}
