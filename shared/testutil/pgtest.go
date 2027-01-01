package testutil

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// migrationsDir returns the absolute path to shared/db/migrations/.
func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "db", "migrations")
}

// Migration identifies a SQL migration file by name (e.g. "001_initial.up.sql").
// Filenames carry the .up.sql suffix to match the golang-migrate format the
// production migrator Job consumes (see shared/db/Dockerfile + the
// db-migrations ArgoCD App). docker-compose's postgres entrypoint applies
// any *.sql in /docker-entrypoint-initdb.d, so the same files are used in
// every environment without copying.
type Migration string

const (
	MigrationInitial             Migration = "001_initial.up.sql"
	MigrationUserService         Migration = "002_user_service.up.sql"
	MigrationRating              Migration = "003_rating_service.up.sql"
	MigrationAdmin               Migration = "004_admin.up.sql"
	MigrationRebrand             Migration = "005_rebrand_rootaccess.up.sql"
	MigrationAchievements        Migration = "006_achievements_update.up.sql"
	MigrationBotProfile          Migration = "007_bot_profile.up.sql"
	MigrationRatingHistoryUnique Migration = "008_rating_history_unique.up.sql"
	MigrationEventOutbox         Migration = "010_event_outbox.up.sql"
	MigrationAchievementEvents   Migration = "011_achievement_events.up.sql"
	MigrationUserTaskOutbox      Migration = "013_user_task_outbox.up.sql"
	MigrationCoopResults         Migration = "014_cooperative_results.up.sql"
	MigrationRefreshFamilies     Migration = "016_refresh_token_families.up.sql"
	MigrationAdminAborted        Migration = "017_admin_aborted_results.up.sql"
	MigrationAuditTrail          Migration = "018_audit_trail.up.sql"
	MigrationDMReadWindows       Migration = "019_dm_read_audit_windows.up.sql"
	MigrationProfileIdentity     Migration = "020_profile_identity.up.sql"
	MigrationDefaultAvatars      Migration = "021_generated_default_avatars.up.sql"
	MigrationResultsUnique       Migration = "022_game_results_unique_session.up.sql"
	MigrationWithdrawals         Migration = "023_session_withdrawals.up.sql"
	MigrationPlayerFeedback      Migration = "024_player_feedback.up.sql"
	MigrationAuditLogReason      Migration = "025_audit_log_reason.up.sql"
	MigrationQueryIndexes        Migration = "026_query_indexes.up.sql"
	MigrationMessageGifs         Migration = "027_message_gifs.up.sql"
	MigrationSimultaneousCommits Migration = "029_simultaneous_commits.up.sql"
	MigrationSoloSessions        Migration = "031_solo_sessions.up.sql"
	MigrationOneActiveSession    Migration = "033_one_active_session_per_room.up.sql"
	MigrationResultsLoser        Migration = "035_game_results_loser.up.sql"
	MigrationNormalizeEmails     Migration = "036_normalize_allowed_emails.up.sql"
)

// AllMigrations returns every *.up.sql migration in version order: the full
// chain production applies, for tests that need the complete schema.
func AllMigrations(t testing.TB) []Migration {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(migrationsDir(), "*.up.sql"))
	if err != nil {
		t.Fatalf("testutil: list migrations: %v", err)
	}
	if len(names) == 0 {
		t.Fatalf("testutil: no migrations in %s", migrationsDir())
	}
	// Zero-padded version prefixes make lexical order the version order.
	slices.Sort(names)
	out := make([]Migration, len(names))
	for i, n := range names {
		out[i] = Migration(filepath.Base(n))
	}
	if err := checkUniqueVersions(out); err != nil {
		t.Fatalf("testutil: %v", err)
	}
	return out
}

// checkUniqueVersions fails when two migration files share a version prefix.
// golang-migrate refuses such a chain, so two PRs that each took the next
// number must fail in CI, not at deploy time.
func checkUniqueVersions(names []Migration) error {
	seen := make(map[string]Migration, len(names))
	for _, n := range names {
		version, _, _ := strings.Cut(string(n), "_")
		if prev, dup := seen[version]; dup {
			return fmt.Errorf("migrations %s and %s share version %s", prev, n, version)
		}
		seen[version] = n
	}
	return nil
}

const (
	pgUser     = "test"
	pgPassword = "test"
	// pgAdminDB is the database the helper connects to for CREATE/DROP
	// DATABASE. Tests never get it.
	pgAdminDB = "postgres"
)

// pgServer is the Postgres container shared by every NewTestDB call in one
// test binary (one Go package). Starting a container costs seconds; creating
// a database from a migrated template costs milliseconds.
type pgServer struct {
	container *postgres.PostgresContainer
	host      string
	port      string
	admin     *pgxpool.Pool

	// mu serializes CREATE DATABASE: Postgres refuses to copy a template
	// while another session is connected to it, and building a template
	// keeps a connection open until its migrations are applied.
	mu        sync.Mutex
	templates map[string]string // migration-set key -> template name
}

var (
	pgOnce   sync.Once
	pgShared *pgServer
	pgErr    error
	dbSeq    atomic.Int64
)

// NewTestDB returns a connection string to a fresh database that has exactly
// the requested migrations applied, in order.
//
// All calls in one test binary share a single Postgres container, started on
// first use. Each distinct migration list is applied once to a template
// database; every call then gets its own database cloned from that template
// (CREATE DATABASE ... TEMPLATE), so tests never see each other's rows and
// can run in parallel. The database is dropped when the test ends. Call
// Main from the package's TestMain to terminate the container when the
// package finishes; without it the testcontainers reaper removes it.
func NewTestDB(t *testing.T, migrations ...Migration) string {
	t.Helper()
	requireDocker(t)
	ctx := context.Background()

	srv, err := sharedPG()
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}

	tmpl, err := srv.template(ctx, migrations)
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}

	name := fmt.Sprintf("test_%d", dbSeq.Add(1))
	srv.mu.Lock()
	_, err = srv.admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" TEMPLATE "+pgx.Identifier{tmpl}.Sanitize())
	srv.mu.Unlock()
	if err != nil {
		t.Fatalf("testutil: create database from %s: %v", tmpl, err)
	}

	t.Cleanup(func() {
		// FORCE terminates connections a test left open (an unclosed pool),
		// so they do not pile up against max_connections in the shared server.
		if _, err := srv.admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Logf("testutil: drop database %s: %v", name, err)
		}
	})

	return srv.dsn(name)
}

// pgImage is the Postgres image docker-compose.yml runs, so tests hit the
// same server build as the local stack. TestPGImageMatchesCompose keeps the
// two in step.
const pgImage = "postgres:19-alpine@sha256:6b82e2d3451fb17269ec8993e3aaad8e02f8d729c8c207a0a3cb83a3e938b6b8"

func sharedPG() (*pgServer, error) {
	pgOnce.Do(func() {
		pgShared, pgErr = startPG(context.Background())
	})
	return pgShared, pgErr
}

func startPG(ctx context.Context) (*pgServer, error) {
	container, err := postgres.Run(ctx, pgImage,
		postgres.WithDatabase(pgAdminDB),
		postgres.WithUsername(pgUser),
		postgres.WithPassword(pgPassword),
		// The module already runs with fsync=off. These trade durability
		// nobody needs in a throwaway server for faster commits and room for
		// the many short-lived pools tests open.
		testcontainers.WithCmdArgs(
			"-c", "synchronous_commit=off",
			"-c", "full_page_writes=off",
			"-c", "max_connections=500",
		),
		// The log line alone can pass before Docker reports the port
		// binding; waiting for the listening port also waits for the mapping.
		testcontainers.WithWaitStrategyAndDeadline(60*time.Second,
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		),
	)
	if err != nil {
		if container != nil {
			_ = container.Terminate(ctx)
		}
		return nil, fmt.Errorf("start postgres container: %w", err)
	}

	srv := &pgServer{container: container, templates: map[string]string{}}
	if srv.host, err = container.Host(ctx); err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("postgres container host: %w", err)
	}
	if srv.port, err = mappedPort(ctx, container, "5432/tcp"); err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("postgres container port: %w", err)
	}

	if srv.admin, err = pgxpool.New(ctx, srv.dsn(pgAdminDB)); err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("connect admin pool: %w", err)
	}
	return srv, nil
}

func (s *pgServer) dsn(db string) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(pgUser, pgPassword),
		Host:     net.JoinHostPort(s.host, s.port),
		Path:     "/" + db,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

// template returns the name of a database with the given migrations applied,
// building it on first request. The template is never handed to a test.
func (s *pgServer) template(ctx context.Context, migrations []Migration) (string, error) {
	names := make([]string, len(migrations))
	for i, m := range migrations {
		names[i] = string(m)
	}
	key := strings.Join(names, "\n")

	s.mu.Lock()
	defer s.mu.Unlock()
	if name, ok := s.templates[key]; ok {
		return name, nil
	}

	sum := sha256.Sum256([]byte(key))
	name := "tmpl_" + hex.EncodeToString(sum[:8])
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := s.admin.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		return "", fmt.Errorf("create template %s: %w", name, err)
	}

	// On failure drop the half-built template, so the next test with the
	// same list reports the migration error again instead of "already exists".
	fail := func(err error) (string, error) {
		_, _ = s.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)")
		return "", err
	}

	if err := applyMigrations(ctx, s.dsn(name), migrations); err != nil {
		return fail(err)
	}

	// No connections allowed: a stray session on the template would make
	// every later CREATE DATABASE ... TEMPLATE fail.
	if _, err := s.admin.Exec(ctx, "ALTER DATABASE "+ident+" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false"); err != nil {
		return fail(fmt.Errorf("seal template %s: %w", name, err))
	}

	s.templates[key] = name
	return name, nil
}

func applyMigrations(ctx context.Context, dsn string, migrations []Migration) error {
	// A single connection, closed before returning, so the template has no
	// sessions left when it is copied.
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect for migrations: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	// os.Root keeps a Migration name from reading outside the directory.
	dir, err := os.OpenRoot(migrationsDir())
	if err != nil {
		return fmt.Errorf("open migrations dir: %w", err)
	}
	defer func() { _ = dir.Close() }()
	for _, m := range migrations {
		sql, err := dir.ReadFile(string(m))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", m, err)
		}
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("run migration %s: %w", m, err)
		}
	}
	return nil
}

// ApplyMigration runs one more migration on a database from NewTestDB, for
// tests of a data migration: seed rows on the earlier schema, then apply it.
func ApplyMigration(t *testing.T, dsn string, m Migration) {
	t.Helper()
	if err := applyMigrations(context.Background(), dsn, []Migration{m}); err != nil {
		t.Fatalf("testutil: %v", err)
	}
}

func (s *pgServer) terminate(ctx context.Context) error {
	s.admin.Close()
	return s.container.Terminate(ctx)
}
