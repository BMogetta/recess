package store_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/auth-service/internal/handler"
	"github.com/recess/auth-service/internal/store"
	"github.com/recess/shared/testutil"
)

type testEnv struct {
	store *store.Store
	// pool connects as the superuser, for seeding and assertions.
	pool *pgxpool.Pool
	// roleDSN logs in as auth-service's role, the one store uses.
	roleDSN string
}

// newTestEnv runs the store as auth-service's database role, so a query
// that needs a grant the role lacks fails here.
func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	roleDSN := testutil.NewServiceDSN(t, dsn, testutil.RoleAuth)

	s, err := store.New(context.Background(), roleDSN)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(s.Close)

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("failed to connect pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return testEnv{store: s, pool: pool, roleDSN: roleDSN}
}

func (e testEnv) seedAllowedEmail(t *testing.T, email, role string) {
	t.Helper()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO allowed_emails (email, role) VALUES ($1, $2::player_role)`,
		email, role,
	)
	if err != nil {
		t.Fatalf("seedAllowedEmail: %v", err)
	}
}

func TestIsEmailAllowed(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.seedAllowedEmail(t, "alice@example.com", "player")

	allowed, err := env.store.IsEmailAllowed(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("IsEmailAllowed: %v", err)
	}
	if !allowed {
		t.Error("expected alice to be allowed")
	}

	allowed, err = env.store.IsEmailAllowed(ctx, "unknown@example.com")
	if err != nil {
		t.Fatalf("IsEmailAllowed: %v", err)
	}
	if allowed {
		t.Error("expected unknown email to not be allowed")
	}
}

// The allow list is stored lowercased; GitHub may report the address with
// capitals or spaces.
func TestIsEmailAllowedIgnoresCaseAndSpaces(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	env.seedAllowedEmail(t, "carol@example.com", "manager")

	for _, email := range []string{"Carol@Example.com", " CAROL@EXAMPLE.COM "} {
		ok, err := env.store.IsEmailAllowed(ctx, email)
		if err != nil || !ok {
			t.Errorf("IsEmailAllowed(%q) = %v, %v; want true", email, ok, err)
		}
	}
	identity, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider: "github", ProviderID: "gh-carol", Email: "Carol@Example.com", Username: "carol",
	})
	if err != nil {
		t.Fatalf("UpsertOAuthIdentity: %v", err)
	}
	player, err := env.store.GetPlayer(ctx, identity.PlayerID)
	if err != nil || player.Role != "manager" {
		t.Errorf("first login role = %q (%v), want the invite's manager", player.Role, err)
	}
}

func TestIsEmailAllowedExpired(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	// Insert an expired entry.
	past := time.Now().Add(-1 * time.Hour)
	_, err := env.pool.Exec(ctx,
		`INSERT INTO allowed_emails (email, role, expires_at) VALUES ($1, 'player', $2)`,
		"expired@example.com", past,
	)
	if err != nil {
		t.Fatalf("insert expired email: %v", err)
	}

	allowed, err := env.store.IsEmailAllowed(ctx, "expired@example.com")
	if err != nil {
		t.Fatalf("IsEmailAllowed: %v", err)
	}
	if allowed {
		t.Error("expected expired email to not be allowed")
	}
}

func TestUpsertOAuthIdentityFirstLogin(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.seedAllowedEmail(t, "bob@example.com", "player")

	avatar := "https://example.com/avatar.png"
	identity, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider:   "github",
		ProviderID: "gh-123",
		Email:      "bob@example.com",
		AvatarURL:  &avatar,
		Username:   "bob",
	})
	if err != nil {
		t.Fatalf("UpsertOAuthIdentity: %v", err)
	}

	if identity.PlayerID == uuid.Nil {
		t.Error("expected non-nil player ID")
	}

	// Verify the player was created.
	player, err := env.store.GetPlayer(ctx, identity.PlayerID)
	if err != nil {
		t.Fatalf("GetPlayer: %v", err)
	}
	if player.Username != "bob" {
		t.Errorf("expected username bob, got %s", player.Username)
	}
	if player.Role != "player" {
		t.Errorf("expected role player, got %s", player.Role)
	}
}

func TestUpsertOAuthIdentitySubsequentLogin(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.seedAllowedEmail(t, "carol@example.com", "player")

	avatar1 := "https://example.com/old.png"
	first, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider:   "github",
		ProviderID: "gh-456",
		Email:      "carol@example.com",
		AvatarURL:  &avatar1,
		Username:   "carol",
	})
	if err != nil {
		t.Fatalf("first login: %v", err)
	}

	// Second login with updated avatar.
	avatar2 := "https://example.com/new.png"
	second, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider:   "github",
		ProviderID: "gh-456",
		Email:      "carol@example.com",
		AvatarURL:  &avatar2,
		Username:   "carol",
	})
	if err != nil {
		t.Fatalf("second login: %v", err)
	}

	if second.PlayerID != first.PlayerID {
		t.Error("expected same player ID on subsequent login")
	}
}

func TestUpsertOAuthIdentityOwnerRole(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.seedAllowedEmail(t, "admin@example.com", "owner")

	identity, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider:   "github",
		ProviderID: "gh-admin",
		Email:      "admin@example.com",
		Username:   "admin",
	})
	if err != nil {
		t.Fatalf("UpsertOAuthIdentity: %v", err)
	}

	player, _ := env.store.GetPlayer(ctx, identity.PlayerID)
	if player.Role != "owner" {
		t.Errorf("expected role owner, got %s", player.Role)
	}
}

func (e testEnv) newPlayer(t *testing.T, email, providerID, username string) uuid.UUID {
	t.Helper()
	e.seedAllowedEmail(t, email, "player")
	id, err := e.store.UpsertOAuthIdentity(context.Background(), handler.UpsertOAuthParams{
		Provider: "github", ProviderID: providerID, Email: email, Username: username,
	})
	if err != nil {
		t.Fatalf("setup player: %v", err)
	}
	return id.PlayerID
}

func tokenHash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func (e testEnv) newFamily(t *testing.T, playerID uuid.UUID, token string) uuid.UUID {
	t.Helper()
	sid, err := e.store.CreateFamily(context.Background(), handler.CreateSessionParams{
		PlayerID:       playerID,
		UserAgent:      "TestAgent/1.0",
		AcceptLanguage: "en-US",
		IPAddress:      "127.0.0.1",
		ExpiresAt:      time.Now().Add(time.Hour),
		TokenHash:      tokenHash(token),
	})
	if err != nil {
		t.Fatalf("CreateFamily: %v", err)
	}
	return sid
}

func (e testEnv) rotate(t *testing.T, oldTok, newTok string, grace time.Duration) (handler.RotateResult, error) {
	t.Helper()
	return e.store.RotateRefreshToken(context.Background(), handler.RotateParams{
		OldHash: tokenHash(oldTok), NewHash: tokenHash(newTok),
		Grace: grace, ExpiresAt: time.Now().Add(2 * time.Hour),
	})
}

func (e testEnv) revokedReason(t *testing.T, sid uuid.UUID) string {
	t.Helper()
	var reason *string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT revoked_reason FROM player_sessions WHERE id = $1`, sid,
	).Scan(&reason); err != nil {
		t.Fatalf("read family: %v", err)
	}
	if reason == nil {
		return ""
	}
	return *reason
}

func TestCreateFamily(t *testing.T) {
	env := newTestEnv(t)
	player := env.newPlayer(t, "dave@example.com", "gh-789", "dave")
	sid := env.newFamily(t, player, "t0")

	var tokens int
	if err := env.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM refresh_tokens WHERE session_id = $1 AND rotated_at IS NULL`, sid,
	).Scan(&tokens); err != nil {
		t.Fatal(err)
	}
	if tokens != 1 {
		t.Errorf("expected 1 current refresh token, got %d", tokens)
	}
}

func TestRotateRefreshToken_ChainGraceAndReuse(t *testing.T) {
	env := newTestEnv(t)
	player := env.newPlayer(t, "erin@example.com", "gh-e", "erin")
	sid := env.newFamily(t, player, "t0")

	res, err := env.rotate(t, "t0", "t1", time.Minute)
	if err != nil || res.Outcome != handler.RotateRotated || res.SessionID != sid || res.PlayerID != player {
		t.Fatalf("first rotation = %+v, %v", res, err)
	}
	// Previous token within grace, successor still current: same pair.
	if res, err := env.rotate(t, "t0", "t1", time.Minute); err != nil || res.Outcome != handler.RotateGrace {
		t.Fatalf("grace rotation = %+v, %v", res, err)
	}
	if res, err := env.rotate(t, "t1", "t2", time.Minute); err != nil || res.Outcome != handler.RotateRotated {
		t.Fatalf("second rotation = %+v, %v", res, err)
	}
	// t0's successor (t1) is rotated now: t0 is reuse even within grace.
	if res, err := env.rotate(t, "t0", "t1", time.Minute); err != nil || res.Outcome != handler.RotateReused || res.SessionID != sid {
		t.Fatalf("stale token = %+v, %v; want reuse", res, err)
	}
	if got := env.revokedReason(t, sid); got != handler.RevokeReasonRefreshReuse {
		t.Errorf("revoked_reason = %q, want %q", got, handler.RevokeReasonRefreshReuse)
	}
	// The family is gone for everyone, including the current token.
	if _, err := env.rotate(t, "t2", "t3", time.Minute); !errors.Is(err, handler.ErrFamilyInactive) {
		t.Errorf("current token after reuse: err = %v, want ErrFamilyInactive", err)
	}
}

func TestRotateRefreshToken_PreviousTokenAfterGraceIsReuse(t *testing.T) {
	env := newTestEnv(t)
	player := env.newPlayer(t, "finn@example.com", "gh-f", "finn")
	sid := env.newFamily(t, player, "t0")
	if _, err := env.rotate(t, "t0", "t1", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(context.Background(),
		`UPDATE refresh_tokens SET rotated_at = NOW() - INTERVAL '1 hour' WHERE token_hash = $1`, tokenHash("t0"),
	); err != nil {
		t.Fatal(err)
	}
	if res, err := env.rotate(t, "t0", "t1", 10*time.Second); err != nil || res.Outcome != handler.RotateReused {
		t.Fatalf("rotation after grace = %+v, %v; want reuse", res, err)
	}
	if env.revokedReason(t, sid) == "" {
		t.Error("family still active after reuse")
	}
}

func TestRotateRefreshToken_UnknownAndExpired(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.rotate(t, "nope", "nope2", time.Minute); !errors.Is(err, handler.ErrRefreshTokenUnknown) {
		t.Errorf("unknown token: err = %v", err)
	}
	player := env.newPlayer(t, "gus@example.com", "gh-g", "gus")
	sid := env.newFamily(t, player, "t0")
	if _, err := env.pool.Exec(context.Background(),
		`UPDATE player_sessions SET expires_at = NOW() - INTERVAL '1 second' WHERE id = $1`, sid,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := env.rotate(t, "t0", "t1", time.Minute); !errors.Is(err, handler.ErrFamilyInactive) {
		t.Errorf("expired family: err = %v", err)
	}
}

// FindRefreshFamily names the family of any token it holds, rotated ones
// included (the rotation decides about reuse), and changes nothing.
func TestFindRefreshFamily(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.store.FindRefreshFamily(ctx, tokenHash("nope")); !errors.Is(err, handler.ErrRefreshTokenUnknown) {
		t.Errorf("unknown token: err = %v", err)
	}
	player := env.newPlayer(t, "ivy@example.com", "gh-i", "ivy")
	sid := env.newFamily(t, player, "t0")
	if _, err := env.rotate(t, "t0", "t1", time.Minute); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"t0", "t1"} {
		fam, err := env.store.FindRefreshFamily(ctx, tokenHash(tok))
		if err != nil || fam.SessionID != sid || fam.PlayerID != player {
			t.Errorf("%s: fam = %+v, err = %v, want %s of %s", tok, fam, err, sid, player)
		}
	}
	if res, err := env.rotate(t, "t1", "t2", time.Minute); err != nil || res.Outcome != handler.RotateRotated {
		t.Errorf("the lookup must leave t1 current: %+v %v", res, err)
	}
	if _, err := env.pool.Exec(ctx,
		`UPDATE player_sessions SET revoked_at = NOW() WHERE id = $1`, sid,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.FindRefreshFamily(ctx, tokenHash("t2")); !errors.Is(err, handler.ErrFamilyInactive) {
		t.Errorf("revoked family: err = %v", err)
	}
}

// Concurrent refreshes with the same token serialize on the family row: one
// rotates, the others get the grace outcome, none fails or revokes.
func TestRotateRefreshToken_ConcurrentSameToken(t *testing.T) {
	env := newTestEnv(t)
	player := env.newPlayer(t, "hal@example.com", "gh-h", "hal")
	sid := env.newFamily(t, player, "t0")

	const n = 8
	outcomes := make(chan handler.RotateOutcome, n)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := env.store.RotateRefreshToken(context.Background(), handler.RotateParams{
				OldHash: tokenHash("t0"), NewHash: tokenHash("t1"),
				Grace: time.Minute, ExpiresAt: time.Now().Add(time.Hour),
			})
			if err != nil {
				errs <- err
				return
			}
			outcomes <- res.Outcome
		}()
	}
	wg.Wait()
	close(outcomes)
	close(errs)
	for err := range errs {
		t.Errorf("concurrent rotation: %v", err)
	}
	rotated := 0
	for o := range outcomes {
		switch o {
		case handler.RotateRotated:
			rotated++
		case handler.RotateGrace:
		default:
			t.Errorf("unexpected outcome %v", o)
		}
	}
	if rotated != 1 {
		t.Errorf("rotated %d times, want exactly 1", rotated)
	}
	if env.revokedReason(t, sid) != "" {
		t.Error("concurrent refresh revoked the family")
	}
}

func TestGetPlayerDeletedReturnsError(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	// Create a player then soft-delete.
	env.seedAllowedEmail(t, "ghost@example.com", "player")

	identity, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider:   "github",
		ProviderID: "gh-ghost",
		Email:      "ghost@example.com",
		Username:   "ghost",
	})
	if err != nil {
		t.Fatalf("setup player: %v", err)
	}

	_, err = env.pool.Exec(ctx,
		`UPDATE players SET deleted_at = NOW() WHERE id = $1`,
		identity.PlayerID,
	)
	if err != nil {
		t.Fatalf("soft-delete: %v", err)
	}

	_, err = env.store.GetPlayer(ctx, identity.PlayerID)
	if !errors.Is(err, handler.ErrPlayerNotFound) {
		t.Errorf("deleted player: err = %v, want ErrPlayerNotFound", err)
	}
	if _, err := env.store.GetPlayer(ctx, uuid.New()); !errors.Is(err, handler.ErrPlayerNotFound) {
		t.Errorf("unknown player: err = %v, want ErrPlayerNotFound", err)
	}
}

func TestRevokeFamilyIsScopedToOwner(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	alice := env.newPlayer(t, "alice@example.com", "gh-a", "alice")
	bob := env.newPlayer(t, "bob@example.com", "gh-b", "bob")
	aliceSess := env.newFamily(t, alice, "a0")
	bobSess := env.newFamily(t, bob, "b0")

	if ok, err := env.store.RevokeFamily(ctx, bobSess, alice, handler.RevokeReasonLogout); err != nil || ok {
		t.Fatalf("revoking another player's family: ok=%v err=%v", ok, err)
	}
	if env.revokedReason(t, bobSess) != "" {
		t.Fatal("another player's family was revoked")
	}
	if ok, err := env.store.RevokeFamily(ctx, aliceSess, alice, handler.RevokeReasonLogout); err != nil || !ok {
		t.Fatalf("RevokeFamily: ok=%v err=%v", ok, err)
	}
	if got := env.revokedReason(t, aliceSess); got != handler.RevokeReasonLogout {
		t.Fatalf("revoked_reason = %q", got)
	}
	if ok, _ := env.store.RevokeFamily(ctx, aliceSess, alice, handler.RevokeReasonLogout); ok {
		t.Error("revoking twice reported a revocation")
	}
}

func TestRevokeAllFamilies(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	p := env.newPlayer(t, "ivy@example.com", "gh-i", "ivy")
	other := env.newPlayer(t, "jo@example.com", "gh-j", "jo")
	s1, s2 := env.newFamily(t, p, "p1"), env.newFamily(t, p, "p2")
	keep := env.newFamily(t, other, "o1")

	ids, err := env.store.RevokeAllFamilies(ctx, p, handler.RevokeReasonBanned)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]bool{}
	for _, id := range ids {
		got[id] = true
	}
	if len(ids) != 2 || !got[s1] || !got[s2] {
		t.Errorf("revoked ids = %v, want %s and %s", ids, s1, s2)
	}
	if env.revokedReason(t, keep) != "" {
		t.Error("another player's family was revoked")
	}

	// A redelivered ban finds nothing active but still gets the families it
	// revoked moments ago, so it can denylist them again.
	again, err := env.store.RevokeAllFamilies(ctx, p, handler.RevokeReasonBanned)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 2 {
		t.Errorf("redelivery returned %v, want the 2 recently revoked families", again)
	}
	// Families revoked longer ago than the denylist TTL are not returned.
	if _, err := env.pool.Exec(ctx,
		`UPDATE player_sessions SET revoked_at = NOW() - INTERVAL '1 hour' WHERE player_id = $1`, p,
	); err != nil {
		t.Fatal(err)
	}
	if old, err := env.store.RevokeAllFamilies(ctx, p, handler.RevokeReasonBanned); err != nil || len(old) != 0 {
		t.Errorf("old revocations: %v, %v; want none", old, err)
	}
}

// A first login whose username already belongs to someone must get a new
// player, never the existing one. The old ON CONFLICT DO UPDATE linked the
// new GitHub identity to the holder of the name: a GitHub login freed by a
// rename, or "bot-easy-1" matching the seeded bot_easy_1, handed over that
// account and its role.
func TestUpsertOAuthIdentityNeverLinksByUsername(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	var victim uuid.UUID
	if err := env.pool.QueryRow(ctx,
		`INSERT INTO players (username, role) VALUES ('victim', 'owner') RETURNING id`,
	).Scan(&victim); err != nil {
		t.Fatalf("seed victim: %v", err)
	}
	env.seedAllowedEmail(t, "mallory@example.com", "player")

	identity, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider:   "github",
		ProviderID: "gh-mallory",
		Email:      "mallory@example.com",
		Username:   "victim",
	})
	if err != nil {
		t.Fatalf("UpsertOAuthIdentity: %v", err)
	}
	if identity.PlayerID == victim {
		t.Fatal("new GitHub identity was linked to the existing player with the same username")
	}
	p, err := env.store.GetPlayer(ctx, identity.PlayerID)
	if err != nil {
		t.Fatalf("GetPlayer: %v", err)
	}
	if p.Role != "player" || p.Username == "victim" || !strings.HasPrefix(p.Username, "victim_") {
		t.Fatalf("new player = %+v", p)
	}
}

func TestUpsertOAuthIdentityLongLogin(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	env.seedAllowedEmail(t, "long@example.com", "player")

	login := strings.Repeat("a", 39) // GitHub's maximum login length
	identity, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider: "github", ProviderID: "gh-long", Email: "long@example.com", Username: login,
	})
	if err != nil {
		t.Fatalf("UpsertOAuthIdentity: %v", err)
	}
	p, _ := env.store.GetPlayer(ctx, identity.PlayerID)
	if p.Username != login[:32] {
		t.Fatalf("username = %q", p.Username)
	}

	// A second account whose login shares the first 32 characters.
	env.seedAllowedEmail(t, "long2@example.com", "player")
	second, err := env.store.UpsertOAuthIdentity(ctx, handler.UpsertOAuthParams{
		Provider: "github", ProviderID: "gh-long2", Email: "long2@example.com", Username: login + "b",
	})
	if err != nil {
		t.Fatalf("second UpsertOAuthIdentity: %v", err)
	}
	if second.PlayerID == identity.PlayerID {
		t.Fatal("second long login linked to the first player")
	}
}

// Pruning removes dead families and long-rotated tokens, and keeps what a
// browser can still present: live families, their current token and recent
// predecessors (needed for reuse detection).
func TestPruneSessions(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	p := env.newPlayer(t, "kim@example.com", "gh-k", "kim")
	const retention = 7 * 24 * time.Hour

	live := env.newFamily(t, p, "live0")
	if _, err := env.rotate(t, "live0", "live1", time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := env.rotate(t, "live1", "live2", time.Second); err != nil {
		t.Fatal(err)
	}
	// live0 was rotated long ago; live1 recently; live2 is current.
	if _, err := env.pool.Exec(ctx,
		`UPDATE refresh_tokens SET rotated_at = NOW() - INTERVAL '8 days' WHERE token_hash = $1`, tokenHash("live0"),
	); err != nil {
		t.Fatal(err)
	}
	oldRevoked := env.newFamily(t, p, "rev0")
	recentRevoked := env.newFamily(t, p, "rev1")
	oldExpired := env.newFamily(t, p, "exp0")
	if _, err := env.pool.Exec(ctx, `UPDATE player_sessions SET revoked_at = NOW() - INTERVAL '8 days' WHERE id = $1`, oldRevoked); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE player_sessions SET revoked_at = NOW() - INTERVAL '1 day' WHERE id = $1`, recentRevoked); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(ctx, `UPDATE player_sessions SET expires_at = NOW() - INTERVAL '8 days' WHERE id = $1`, oldExpired); err != nil {
		t.Fatal(err)
	}

	families, tokens, err := env.store.PruneSessions(ctx, retention)
	if err != nil {
		t.Fatal(err)
	}
	if families != 2 {
		t.Errorf("families pruned = %d, want 2 (old revoked, old expired)", families)
	}
	if tokens != 1 {
		t.Errorf("rotated tokens pruned = %d, want 1 (live0)", tokens)
	}
	exists := func(q string, arg any) bool {
		var ok bool
		if err := env.pool.QueryRow(ctx, q, arg).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	for _, id := range []uuid.UUID{live, recentRevoked} {
		if !exists(`SELECT EXISTS(SELECT 1 FROM player_sessions WHERE id = $1)`, id) {
			t.Errorf("family %s was pruned", id)
		}
	}
	for _, tok := range []string{"live1", "live2"} {
		if !exists(`SELECT EXISTS(SELECT 1 FROM refresh_tokens WHERE token_hash = $1)`, tokenHash(tok)) {
			t.Errorf("token %s was pruned", tok)
		}
	}
	// The recent predecessor still triggers reuse detection after pruning
	// (no grace window here, so it counts as reuse).
	if res, err := env.rotate(t, "live1", "live2", 0); err != nil || res.Outcome != handler.RotateReused {
		t.Errorf("recent predecessor after pruning = %+v, %v; want reuse", res, err)
	}
}
