package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/avatar"
	"github.com/recess/shared/testutil"
)

type testEnv struct {
	store store.Store
	// pool connects as the superuser, for seeding and assertions.
	pool *pgxpool.Pool
	// roleDSN logs in as user-service's role; empty when the store runs as
	// the superuser (data migration tests on a partial schema).
	roleDSN string
}

// migrationsUpToProfileIdentity is the schema the store runs on, before the
// data-only migration 021.
var migrationsUpToProfileIdentity = []testutil.Migration{testutil.MigrationInitial, testutil.MigrationUserService, testutil.MigrationAdmin, testutil.MigrationAchievements, testutil.MigrationBotProfile, testutil.MigrationAchievementEvents, testutil.MigrationUserTaskOutbox, testutil.MigrationRefreshFamilies, testutil.MigrationAuditTrail, testutil.MigrationDMReadWindows, testutil.MigrationProfileIdentity, testutil.MigrationAuditLogReason}

// auditBy is the audit entry admin store writes take in tests; actor must be
// a player (admin.audit_logs.actor_id references players).
func auditBy(actor uuid.UUID) store.AuditEntry {
	return store.AuditEntry{ActorID: actor, Action: "test_action", TargetType: "test", TargetID: "t"}
}

// newTestEnv runs the store as user-service's database role on the full
// schema, so a query that needs a grant the role lacks fails here.
func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	roleDSN := testutil.NewServiceDSN(t, dsn, testutil.RoleUser)
	env := newEnv(t, roleDSN, dsn)
	env.roleDSN = roleDSN
	return env
}

// newTestEnvFromDSN runs the store as the superuser on dsn, for tests of a
// data migration that need an earlier schema than the one with the roles.
func newTestEnvFromDSN(t *testing.T, dsn string) testEnv {
	t.Helper()
	return newEnv(t, dsn, dsn)
}

func newEnv(t *testing.T, storeDSN, adminDSN string) testEnv {
	t.Helper()

	s, err := store.New(context.Background(), storeDSN)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), adminDSN)
	if err != nil {
		t.Fatalf("failed to connect pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return testEnv{store: s, pool: pool}
}

func (e testEnv) seedPlayer(t *testing.T, username string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO players (id, username) VALUES ($1, $2)`, id, username)
	if err != nil {
		t.Fatalf("seedPlayer: %v", err)
	}
	return id
}

// --- Friendships -------------------------------------------------------------

func friendshipRows(t *testing.T, env testEnv, a, b uuid.UUID) []store.Friendship {
	t.Helper()
	rows, err := env.pool.Query(context.Background(), `
		SELECT requester_id, addressee_id, status FROM users.friendships
		WHERE (requester_id = $1 AND addressee_id = $2) OR (requester_id = $2 AND addressee_id = $1)
	`, a, b)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []store.Friendship
	for rows.Next() {
		var f store.Friendship
		if err := rows.Scan(&f.RequesterID, &f.AddresseeID, &f.Status); err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

func TestSendFriendRequest_ReverseDirection(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SendFriendRequest(ctx, alice, bob); err != nil {
		t.Fatalf("alice -> bob: %v", err)
	}
	if _, err := env.store.SendFriendRequest(ctx, alice, bob); !errors.Is(err, store.ErrFriendRequestPending) {
		t.Errorf("duplicate alice -> bob: got %v, want ErrFriendRequestPending", err)
	}

	f, err := env.store.SendFriendRequest(ctx, bob, alice)
	if err != nil {
		t.Fatalf("bob -> alice: %v", err)
	}
	if f.Status != store.FriendshipStatusAccepted || f.RequesterID != alice || f.AddresseeID != bob {
		t.Errorf("bob -> alice returned %+v, want alice's request accepted", f)
	}
	if rows := friendshipRows(t, env, alice, bob); len(rows) != 1 {
		t.Errorf("expected one friendship row, got %+v", rows)
	}

	for _, pair := range [][2]uuid.UUID{{alice, bob}, {bob, alice}} {
		if _, err := env.store.SendFriendRequest(ctx, pair[0], pair[1]); !errors.Is(err, store.ErrAlreadyFriends) {
			t.Errorf("request between friends %v: got %v, want ErrAlreadyFriends", pair, err)
		}
	}

	carol := env.seedPlayer(t, "carol")
	if _, err := env.store.BlockPlayer(ctx, carol, alice); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SendFriendRequest(ctx, alice, carol); !errors.Is(err, store.ErrFriendshipBlocked) {
		t.Errorf("request to a blocker: got %v, want ErrFriendshipBlocked", err)
	}
}

// Two players asking each other at the same moment end up as one accepted
// friendship, not two pending rows.
func TestSendFriendRequest_ConcurrentReverseRequests(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		a := env.seedPlayer(t, fmt.Sprintf("a%d", i))
		b := env.seedPlayer(t, fmt.Sprintf("b%d", i))

		var wg sync.WaitGroup
		errs := make([]error, 2)
		for j, pair := range [][2]uuid.UUID{{a, b}, {b, a}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[j] = env.store.SendFriendRequest(ctx, pair[0], pair[1])
			}()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v", i, err)
			}
		}
		rows := friendshipRows(t, env, a, b)
		if len(rows) != 1 || rows[0].Status != store.FriendshipStatusAccepted {
			t.Fatalf("round %d: expected one accepted row, got %+v", i, rows)
		}
	}
}

func TestFriendRequestFlow(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	// Send request.
	f, err := env.store.SendFriendRequest(ctx, alice, bob)
	if err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}
	if f.Status != store.FriendshipStatusPending {
		t.Errorf("expected pending, got %s", f.Status)
	}

	// Pending requests visible to bob.
	pending, err := env.store.ListPendingFriendRequests(ctx, bob)
	if err != nil {
		t.Fatalf("ListPendingFriendRequests: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending, got %d", len(pending))
	}
	if pending[0].FriendUsername != "alice" {
		t.Errorf("expected alice, got %s", pending[0].FriendUsername)
	}

	// Accept.
	accepted, err := env.store.AcceptFriendRequest(ctx, alice, bob)
	if err != nil {
		t.Fatalf("AcceptFriendRequest: %v", err)
	}
	if accepted.Status != store.FriendshipStatusAccepted {
		t.Errorf("expected accepted, got %s", accepted.Status)
	}

	// Both see each other as friends.
	friends, _ := env.store.ListFriends(ctx, alice)
	if len(friends) != 1 || friends[0].FriendUsername != "bob" {
		t.Error("alice should see bob as friend")
	}

	friends, _ = env.store.ListFriends(ctx, bob)
	if len(friends) != 1 || friends[0].FriendUsername != "alice" {
		t.Error("bob should see alice as friend")
	}
}

func TestDeclineFriendRequest(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SendFriendRequest(ctx, alice, bob); err != nil {
		t.Fatal(err)
	}

	if err := env.store.DeclineFriendRequest(ctx, alice, bob); err != nil {
		t.Fatalf("DeclineFriendRequest: %v", err)
	}

	f, _ := env.store.GetFriendship(ctx, alice, bob)
	if f.Status != "" {
		t.Errorf("expected empty status after decline, got %s", f.Status)
	}
}

func TestRemoveFriend(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SendFriendRequest(ctx, alice, bob); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.AcceptFriendRequest(ctx, alice, bob); err != nil {
		t.Fatal(err)
	}

	if err := env.store.RemoveFriend(ctx, bob, alice); err != nil {
		t.Fatalf("RemoveFriend: %v", err)
	}

	friends, _ := env.store.ListFriends(ctx, alice)
	if len(friends) != 0 {
		t.Error("expected no friends after removal")
	}
}

func TestBlockAndUnblock(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	blocked, err := env.store.BlockPlayer(ctx, alice, bob)
	if err != nil {
		t.Fatalf("BlockPlayer: %v", err)
	}
	if blocked.Status != store.FriendshipStatusBlocked {
		t.Errorf("expected blocked, got %s", blocked.Status)
	}

	if err := env.store.UnblockPlayer(ctx, alice, bob); err != nil {
		t.Fatalf("UnblockPlayer: %v", err)
	}

	f, _ := env.store.GetFriendship(ctx, alice, bob)
	if f.Status != "" {
		t.Errorf("expected empty status after unblock, got %s", f.Status)
	}
}

// A block replaces the friendship in both directions: whoever sent the
// original request, no row afterwards says the players are friends or have a
// request open, and unblocking leaves room for a fresh request.
func TestBlockFriend_BothDirections(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	for _, tc := range []struct {
		name               string
		accepted           bool
		blockerIsRequester bool
	}{
		{"requester blocks friend", true, true},
		{"addressee blocks friend", true, false},
		{"requester blocks pending", false, true},
		{"addressee blocks pending", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requester := env.seedPlayer(t, "r-"+uuid.NewString()[:8])
			addressee := env.seedPlayer(t, "a-"+uuid.NewString()[:8])
			if _, err := env.store.SendFriendRequest(ctx, requester, addressee); err != nil {
				t.Fatal(err)
			}
			if tc.accepted {
				if _, err := env.store.AcceptFriendRequest(ctx, requester, addressee); err != nil {
					t.Fatal(err)
				}
			}
			blocker, blocked := addressee, requester
			if tc.blockerIsRequester {
				blocker, blocked = requester, addressee
			}

			if _, err := env.store.BlockPlayer(ctx, blocker, blocked); err != nil {
				t.Fatalf("BlockPlayer: %v", err)
			}
			rows := friendshipRows(t, env, blocker, blocked)
			if len(rows) != 1 || rows[0].RequesterID != blocker || rows[0].Status != store.FriendshipStatusBlocked {
				t.Fatalf("after block: got %+v, want only the blocker's block", rows)
			}
			for _, p := range []uuid.UUID{blocker, blocked} {
				if friends, _ := env.store.ListFriends(ctx, p); len(friends) != 0 {
					t.Errorf("friends of %v after block: %+v", p, friends)
				}
				if pending, _ := env.store.ListPendingFriendRequests(ctx, p); len(pending) != 0 {
					t.Errorf("pending requests of %v after block: %+v", p, pending)
				}
			}
			if err := env.store.RemoveFriend(ctx, blocker, blocked); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("RemoveFriend on a block: got %v, want ErrNotFound", err)
			}

			if err := env.store.UnblockPlayer(ctx, blocker, blocked); err != nil {
				t.Fatalf("UnblockPlayer: %v", err)
			}
			if rows := friendshipRows(t, env, blocker, blocked); len(rows) != 0 {
				t.Fatalf("after unblock: got %+v, want no rows", rows)
			}
			f, err := env.store.SendFriendRequest(ctx, blocked, blocker)
			if err != nil {
				t.Fatalf("request after unblock: %v", err)
			}
			if f.Status != store.FriendshipStatusPending {
				t.Errorf("request after unblock: status %s, want pending", f.Status)
			}
		})
	}
}

// When both players block each other, each block is lifted only by its owner.
func TestBlockPlayer_MutualBlocks(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	for _, pair := range [][2]uuid.UUID{{alice, bob}, {bob, alice}} {
		if _, err := env.store.BlockPlayer(ctx, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	if rows := friendshipRows(t, env, alice, bob); len(rows) != 2 {
		t.Fatalf("after mutual blocks: got %+v, want both blocks", rows)
	}
	if err := env.store.UnblockPlayer(ctx, alice, bob); err != nil {
		t.Fatal(err)
	}
	rows := friendshipRows(t, env, alice, bob)
	if len(rows) != 1 || rows[0].RequesterID != bob || rows[0].Status != store.FriendshipStatusBlocked {
		t.Fatalf("after alice unblocks: got %+v, want bob's block", rows)
	}
	if _, err := env.store.SendFriendRequest(ctx, alice, bob); !errors.Is(err, store.ErrFriendshipBlocked) {
		t.Errorf("request while bob still blocks: got %v, want ErrFriendshipBlocked", err)
	}
}

func TestListBlockedPlayers(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")
	carol := env.seedPlayer(t, "carol")
	dave := env.seedPlayer(t, "dave")

	if _, err := env.store.BlockPlayer(ctx, alice, bob); err != nil {
		t.Fatalf("BlockPlayer bob: %v", err)
	}
	if _, err := env.store.BlockPlayer(ctx, alice, carol); err != nil {
		t.Fatalf("BlockPlayer carol: %v", err)
	}
	// Blocks placed on alice, and her pending requests, are not in her list.
	if _, err := env.store.BlockPlayer(ctx, dave, alice); err != nil {
		t.Fatalf("BlockPlayer by dave: %v", err)
	}
	eve := env.seedPlayer(t, "eve")
	if _, err := env.store.SendFriendRequest(ctx, alice, eve); err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}

	list, err := env.store.ListBlockedPlayers(ctx, alice)
	if err != nil {
		t.Fatalf("ListBlockedPlayers: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 blocked players, got %d: %+v", len(list), list)
	}
	got := map[uuid.UUID]string{}
	for _, b := range list {
		got[b.PlayerID] = b.Username
		if b.Avatar.Style == "" {
			t.Errorf("expected an avatar for %s", b.Username)
		}
		if b.BlockedAt.IsZero() {
			t.Errorf("expected blocked_at for %s", b.Username)
		}
	}
	if got[bob] != "bob" || got[carol] != "carol" {
		t.Errorf("unexpected list: %+v", got)
	}

	if err := env.store.UnblockPlayer(ctx, alice, bob); err != nil {
		t.Fatalf("UnblockPlayer: %v", err)
	}
	list, err = env.store.ListBlockedPlayers(ctx, alice)
	if err != nil {
		t.Fatalf("ListBlockedPlayers after unblock: %v", err)
	}
	if len(list) != 1 || list[0].PlayerID != carol {
		t.Errorf("expected only carol after unblock, got %+v", list)
	}

	empty, err := env.store.ListBlockedPlayers(ctx, bob)
	if err != nil {
		t.Fatalf("ListBlockedPlayers empty: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Errorf("expected an empty, non-nil list, got %#v", empty)
	}
}

// --- Mutes -------------------------------------------------------------------

func TestMuteAndUnmute(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if err := env.store.MutePlayer(ctx, alice, bob); err != nil {
		t.Fatalf("MutePlayer: %v", err)
	}

	muted, err := env.store.GetMutedPlayers(ctx, alice)
	if err != nil {
		t.Fatalf("GetMutedPlayers: %v", err)
	}
	if len(muted) != 1 || muted[0].MutedID != bob {
		t.Error("expected bob in muted list")
	}

	// Mute again is idempotent (ON CONFLICT DO NOTHING).
	if err := env.store.MutePlayer(ctx, alice, bob); err != nil {
		t.Fatalf("MutePlayer idempotent: %v", err)
	}

	if err := env.store.UnmutePlayer(ctx, alice, bob); err != nil {
		t.Fatalf("UnmutePlayer: %v", err)
	}

	muted, _ = env.store.GetMutedPlayers(ctx, alice)
	if len(muted) != 0 {
		t.Error("expected no muted players after unmute")
	}
}

func (e testEnv) seedPlayerWithRole(t *testing.T, username string, role store.PlayerRole) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO players (id, username, role) VALUES ($1, $2, $3)`, id, username, role)
	if err != nil {
		t.Fatalf("seedPlayerWithRole: %v", err)
	}
	return id
}

// The store enforces the ban hierarchy on its own, using the actor's current
// DB role, so a stale JWT or a handler bug cannot ban a peer or an owner.
func TestIssueBan_RoleHierarchy(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayerWithRole(t, "owner", store.RoleOwner)
	manager := env.seedPlayerWithRole(t, "manager", store.RoleManager)
	manager2 := env.seedPlayerWithRole(t, "manager2", store.RoleManager)
	player := env.seedPlayerWithRole(t, "player", store.RolePlayer)

	denied := []struct {
		name          string
		actor, target uuid.UUID
	}{
		{"manager bans owner", manager, owner},
		{"manager bans manager", manager, manager2},
		{"owner bans self", owner, owner},
		{"player bans player", player, manager},
	}
	for _, tc := range denied {
		if _, err := env.store.IssueBan(ctx, store.IssueBanParams{PlayerID: tc.target, BannedBy: tc.actor}, auditBy(tc.actor)); !errors.Is(err, store.ErrForbidden) {
			t.Errorf("%s: expected ErrForbidden, got %v", tc.name, err)
		}
	}
	for _, id := range []uuid.UUID{owner, manager, manager2} {
		if active, _ := env.store.CheckActiveBan(ctx, id); active != nil {
			t.Errorf("player %s was banned by a denied call", id)
		}
	}

	ban, err := env.store.IssueBan(ctx, store.IssueBanParams{PlayerID: manager2, BannedBy: owner}, auditBy(owner))
	if err != nil {
		t.Fatalf("owner bans manager: %v", err)
	}
	if err := env.store.LiftBan(ctx, ban.ID, manager, auditBy(manager)); !errors.Is(err, store.ErrForbidden) {
		t.Errorf("manager lifts manager ban: expected ErrForbidden, got %v", err)
	}
	if err := env.store.LiftBan(ctx, ban.ID, owner, auditBy(owner)); err != nil {
		t.Errorf("owner lifts manager ban: %v", err)
	}
	if err := env.store.LiftBan(ctx, ban.ID, owner, auditBy(owner)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("lifting twice: expected ErrNotFound, got %v", err)
	}
}

// When rows exist in both directions (B blocks A after A's request to B was
// accepted), GetFriendship must report the block so DM and join gates see it.
func TestGetFriendship_BlockWinsOverReverseRow(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SendFriendRequest(ctx, alice, bob); err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}
	if _, err := env.store.AcceptFriendRequest(ctx, alice, bob); err != nil {
		t.Fatalf("AcceptFriendRequest: %v", err)
	}
	if _, err := env.store.BlockPlayer(ctx, bob, alice); err != nil {
		t.Fatalf("BlockPlayer: %v", err)
	}

	for _, pair := range [][2]uuid.UUID{{alice, bob}, {bob, alice}} {
		f, err := env.store.GetFriendship(ctx, pair[0], pair[1])
		if err != nil {
			t.Fatalf("GetFriendship: %v", err)
		}
		if f.Status != store.FriendshipStatusBlocked || f.RequesterID != bob {
			t.Errorf("GetFriendship(%s, %s) = %s by %s, want blocked by bob", pair[0], pair[1], f.Status, f.RequesterID)
		}
	}
}

// A reverse pending request must not hide an accepted friendship.
// SendFriendRequest no longer creates such a row, but rows written before it
// started rejecting them can still exist.
func TestGetFriendship_AcceptedWinsOverReversePending(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	alice := env.seedPlayer(t, "alice")
	bob := env.seedPlayer(t, "bob")

	if _, err := env.store.SendFriendRequest(ctx, alice, bob); err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}
	if _, err := env.store.AcceptFriendRequest(ctx, alice, bob); err != nil {
		t.Fatalf("AcceptFriendRequest: %v", err)
	}
	if _, err := env.pool.Exec(ctx,
		`INSERT INTO users.friendships (requester_id, addressee_id, status) VALUES ($1, $2, 'pending')`,
		bob, alice); err != nil {
		t.Fatalf("insert legacy reverse pending row: %v", err)
	}

	f, err := env.store.GetFriendship(ctx, alice, bob)
	if err != nil {
		t.Fatalf("GetFriendship: %v", err)
	}
	if f.Status != store.FriendshipStatusAccepted {
		t.Errorf("GetFriendship = %s, want accepted", f.Status)
	}
}

// --- Bans --------------------------------------------------------------------

func TestBanFlow(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	admin := env.seedPlayerWithRole(t, "admin", store.RoleManager)
	player := env.seedPlayer(t, "player")

	reason := "cheating"
	expiry := time.Now().Add(24 * time.Hour)
	ban, err := env.store.IssueBan(ctx, store.IssueBanParams{
		PlayerID:  player,
		BannedBy:  admin,
		Reason:    &reason,
		ExpiresAt: &expiry,
	}, auditBy(admin))
	if err != nil {
		t.Fatalf("IssueBan: %v", err)
	}

	// Check active ban.
	active, err := env.store.CheckActiveBan(ctx, player)
	if err != nil {
		t.Fatalf("CheckActiveBan: %v", err)
	}
	if active == nil {
		t.Fatal("expected active ban")
	}
	if active.ID != ban.ID {
		t.Error("active ban ID mismatch")
	}

	// Get ban by ID.
	fetched, err := env.store.GetBan(ctx, ban.ID)
	if err != nil {
		t.Fatalf("GetBan: %v", err)
	}
	if *fetched.Reason != "cheating" {
		t.Errorf("expected reason cheating, got %s", *fetched.Reason)
	}

	// Lift ban.
	if err := env.store.LiftBan(ctx, ban.ID, admin, auditBy(admin)); err != nil {
		t.Fatalf("LiftBan: %v", err)
	}

	active, _ = env.store.CheckActiveBan(ctx, player)
	if active != nil {
		t.Error("expected no active ban after lift")
	}

	// List bans history.
	bans, err := env.store.ListBans(ctx, player)
	if err != nil {
		t.Fatalf("ListBans: %v", err)
	}
	if len(bans) != 1 {
		t.Errorf("expected 1 ban in history, got %d", len(bans))
	}
	if bans[0].LiftedAt == nil {
		t.Error("expected lifted_at to be set")
	}
}

func TestCheckActiveBanNoBan(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "player")

	active, err := env.store.CheckActiveBan(ctx, player)
	if err != nil {
		t.Fatalf("CheckActiveBan: %v", err)
	}
	if active != nil {
		t.Error("expected nil for unbanned player")
	}
}

// --- Reports -----------------------------------------------------------------

func TestReportFlow(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	reporter := env.seedPlayer(t, "reporter")
	reported := env.seedPlayer(t, "reported")
	reviewer := env.seedPlayer(t, "reviewer")

	ctxData, _ := json.Marshal(map[string]string{"game": "tictactoe"})
	report, err := env.store.CreateReport(ctx, store.CreateReportParams{
		ReporterID: reporter,
		ReportedID: reported,
		Reason:     "harassment",
		Context:    ctxData,
	})
	if err != nil {
		t.Fatalf("CreateReport: %v", err)
	}
	if report.Status != store.ReportStatusPending {
		t.Errorf("expected pending, got %s", report.Status)
	}

	// List pending.
	pending, err := env.store.ListPendingReports(ctx, 50, 0)
	if err != nil {
		t.Fatalf("ListPendingReports: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending report, got %d", len(pending))
	}

	// Review.
	resolution := "warning issued"
	err = env.store.ReviewReport(ctx, store.ReviewReportParams{
		ReportID:   report.ID,
		ReviewedBy: reviewer,
		Resolution: &resolution,
	}, auditBy(reviewer))
	if err != nil {
		t.Fatalf("ReviewReport: %v", err)
	}

	// No more pending.
	pending, _ = env.store.ListPendingReports(ctx, 50, 0)
	if len(pending) != 0 {
		t.Error("expected 0 pending after review")
	}

	// List by player.
	reports, _ := env.store.ListReportsByPlayer(ctx, reported)
	if len(reports) != 1 {
		t.Errorf("expected 1 report for player, got %d", len(reports))
	}
	if reports[0].Status != store.ReportStatusReviewed {
		t.Errorf("expected reviewed, got %s", reports[0].Status)
	}
}

// The ban linked to a review must be one of the reported player's bans; the
// store refuses any other and keeps the report pending.
// A report of a player that does not exist is ErrNotFound, not a raw
// foreign key error.
func TestCreateReport_UnknownPlayerNotFound(t *testing.T) {
	env := newTestEnv(t)
	reporter := env.seedPlayer(t, "reporter-unknown")
	_, err := env.store.CreateReport(context.Background(), store.CreateReportParams{
		ReporterID: reporter,
		ReportedID: uuid.New(),
		Reason:     "spam",
		Context:    json.RawMessage(`{}`),
	})
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestReviewReport_BanScopedToReportedPlayer(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	reporter := env.seedPlayer(t, "rr-reporter")
	reported := env.seedPlayer(t, "rr-reported")
	bystander := env.seedPlayer(t, "rr-bystander")
	reviewer := env.seedPlayer(t, "rr-reviewer")
	if _, err := env.pool.Exec(ctx, `UPDATE players SET role = 'owner' WHERE id = $1`, reviewer); err != nil {
		t.Fatal(err)
	}

	report, err := env.store.CreateReport(ctx, store.CreateReportParams{
		ReporterID: reporter, ReportedID: reported, Reason: "spam", Context: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateReport: %v", err)
	}
	otherBan, err := env.store.IssueBan(ctx, store.IssueBanParams{PlayerID: bystander, BannedBy: reviewer}, auditBy(reviewer))
	if err != nil {
		t.Fatalf("IssueBan bystander: %v", err)
	}
	ownBan, err := env.store.IssueBan(ctx, store.IssueBanParams{PlayerID: reported, BannedBy: reviewer}, auditBy(reviewer))
	if err != nil {
		t.Fatalf("IssueBan reported: %v", err)
	}

	err = env.store.ReviewReport(ctx, store.ReviewReportParams{ReportID: report.ID, ReviewedBy: reviewer, BanID: &otherBan.ID}, auditBy(reviewer))
	if !errors.Is(err, store.ErrBanNotOfReportedPlayer) {
		t.Fatalf("ban of another player: got %v, want ErrBanNotOfReportedPlayer", err)
	}
	missing := uuid.New()
	err = env.store.ReviewReport(ctx, store.ReviewReportParams{ReportID: report.ID, ReviewedBy: reviewer, BanID: &missing}, auditBy(reviewer))
	if !errors.Is(err, store.ErrBanNotOfReportedPlayer) {
		t.Fatalf("unknown ban: got %v, want ErrBanNotOfReportedPlayer", err)
	}
	if pending, _ := env.store.ListPendingReports(ctx, 50, 0); len(pending) != 1 {
		t.Fatalf("report must stay pending, got %d pending", len(pending))
	}

	if err := env.store.ReviewReport(ctx, store.ReviewReportParams{ReportID: report.ID, ReviewedBy: reviewer, BanID: &ownBan.ID}, auditBy(reviewer)); err != nil {
		t.Fatalf("ReviewReport with the reported player's ban: %v", err)
	}
	reports, _ := env.store.ListReportsByPlayer(ctx, reported)
	if len(reports) != 1 || reports[0].BanID == nil || *reports[0].BanID != ownBan.ID {
		t.Fatalf("expected the report to link ban %s, got %+v", ownBan.ID, reports)
	}
	if err := env.store.ReviewReport(ctx, store.ReviewReportParams{ReportID: report.ID, ReviewedBy: reviewer}, auditBy(reviewer)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second review: got %v, want ErrNotFound", err)
	}
}

// --- Profiles ----------------------------------------------------------------

func TestProfileUpsertAndGet(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "alice")

	// Get default (no profile row yet).
	profile, err := env.store.GetProfile(ctx, player)
	if err != nil {
		t.Fatalf("GetProfile: %v", err)
	}
	if profile.Bio != nil {
		t.Error("expected nil bio for new player")
	}

	// Upsert.
	bio := "I love board games"
	country := "AR"
	updated, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{
		PlayerID: player,
		Bio:      &bio,
		Country:  &country,
	})
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if *updated.Bio != bio {
		t.Errorf("expected bio %q, got %q", bio, *updated.Bio)
	}
	if *updated.Country != "AR" {
		t.Errorf("expected country AR, got %s", *updated.Country)
	}

	// Update bio only.
	newBio := "Updated bio"
	updated2, _ := env.store.UpsertProfile(ctx, store.UpsertProfileParams{
		PlayerID: player,
		Bio:      &newBio,
		Country:  &country,
	})
	if *updated2.Bio != newBio {
		t.Errorf("expected updated bio")
	}
}

// An unknown or soft-deleted player is ErrNotFound, so the handler answers 404.
func TestProfile_UnknownPlayerNotFound(t *testing.T) {
	env := newTestEnv(t)

	_, err := env.store.GetProfile(context.Background(), uuid.New())
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetProfile(unknown) err = %v, want store.ErrNotFound", err)
	}
}

func TestProfile_DefaultAvatar(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "nobody")

	// No profile row: the API still returns the generated default.
	profile, err := env.store.GetProfile(ctx, player)
	if err != nil {
		t.Fatalf("GetProfile: %v", err)
	}
	want := avatar.Default(player.String())
	if fmt.Sprint(profile.Avatar) != fmt.Sprint(want) {
		t.Fatalf("expected the default avatar without a profile row")
	}

	// Creating the profile row stores no avatar: the default is generated on
	// read, so the profile still returns it.
	created, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player})
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if storedAvatar(t, env, player) != nil {
		t.Fatalf("profile creation must not store an avatar")
	}
	if !avatar.Equal(created.Avatar, want) {
		t.Fatalf("expected the default avatar after profile creation")
	}
}

// storedAvatar returns the raw stored spec, nil when the column is NULL.
func storedAvatar(t *testing.T, env testEnv, player uuid.UUID) []byte {
	t.Helper()
	var stored []byte
	if err := env.pool.QueryRow(context.Background(),
		`SELECT avatar FROM users.player_profiles WHERE player_id = $1`, player).Scan(&stored); err != nil {
		t.Fatalf("read stored avatar: %v", err)
	}
	return stored
}

func TestProfile_SavingTheDefaultAvatarStoresNull(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "plain")

	custom := avatar.Default("another-seed")
	if _, err := env.store.UpdateAvatar(ctx, player, custom); err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	if storedAvatar(t, env, player) == nil {
		t.Fatalf("a customised avatar must be stored")
	}

	profile, err := env.store.UpdateAvatar(ctx, player, avatar.Default(player.String()))
	if err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	if storedAvatar(t, env, player) != nil {
		t.Fatalf("saving the generated default must store NULL")
	}
	if !avatar.Equal(profile.Avatar, avatar.Default(player.String())) {
		t.Fatalf("profile must still return the default")
	}
}

func TestGetAvatars(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	custom := env.seedPlayer(t, "custom")
	plain := env.seedPlayer(t, "plain")
	broken := env.seedPlayer(t, "broken")
	unknown := uuid.New()

	customSpec := avatar.Default("another-seed")
	if _, err := env.store.UpdateAvatar(ctx, custom, customSpec); err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	if _, err := env.pool.Exec(ctx,
		`INSERT INTO users.player_profiles (player_id, avatar) VALUES ($1, '{"version":1,"style":"lorelei","options":{"hair":"retired"}}')`,
		broken); err != nil {
		t.Fatalf("seed invalid avatar: %v", err)
	}

	got, err := env.store.GetAvatars(ctx, []uuid.UUID{custom, plain, broken, unknown})
	if err != nil {
		t.Fatalf("GetAvatars: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d avatars, want 4", len(got))
	}
	if !avatar.Equal(got[custom], customSpec) {
		t.Errorf("customised avatar not returned")
	}
	for _, id := range []uuid.UUID{plain, broken, unknown} {
		if !avatar.Equal(got[id], avatar.Default(id.String())) {
			t.Errorf("player %s: want the generated default", id)
		}
	}

	empty, err := env.store.GetAvatars(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("GetAvatars(nil) = %v, %v; want empty", empty, err)
	}
}

func TestListsCarryAvatars(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	me := env.seedPlayer(t, "me")
	friend := env.seedPlayer(t, "friend")
	requester := env.seedPlayer(t, "requester")

	friendSpec := avatar.Default("friend-custom")
	if _, err := env.store.UpdateAvatar(ctx, friend, friendSpec); err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	if _, err := env.store.SendFriendRequest(ctx, friend, me); err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}
	if _, err := env.store.AcceptFriendRequest(ctx, friend, me); err != nil {
		t.Fatalf("AcceptFriendRequest: %v", err)
	}
	if _, err := env.store.SendFriendRequest(ctx, requester, me); err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}

	friends, err := env.store.ListFriends(ctx, me)
	if err != nil || len(friends) != 1 {
		t.Fatalf("ListFriends = %v, %v", friends, err)
	}
	if !avatar.Equal(friends[0].FriendAvatar, friendSpec) {
		t.Errorf("friend list must carry the friend's saved avatar")
	}

	pending, err := env.store.ListPendingFriendRequests(ctx, me)
	if err != nil || len(pending) != 1 {
		t.Fatalf("ListPendingFriendRequests = %v, %v", pending, err)
	}
	if !avatar.Equal(pending[0].FriendAvatar, avatar.Default(requester.String())) {
		t.Errorf("pending list must carry the requester's default avatar")
	}

	players, err := env.store.ListPlayers(ctx, 50, 0)
	if err != nil {
		t.Fatalf("ListPlayers: %v", err)
	}
	for _, p := range players {
		want := avatar.Default(p.ID.String())
		if p.ID == friend {
			want = friendSpec
		}
		if p.Avatar == nil || !avatar.Equal(*p.Avatar, want) {
			t.Errorf("admin list: player %s has the wrong avatar", p.Username)
		}
	}
}

// TestMigration021ClearsGeneratedDefaults seeds stored specs the way profile
// creation used to (the generated default) next to customised ones, then
// runs migration 021: only the defaults become NULL.
func TestMigration021ClearsGeneratedDefaults(t *testing.T) {
	dsn := testutil.NewTestDB(t, migrationsUpToProfileIdentity...)
	env := newTestEnvFromDSN(t, dsn)

	var defaults, customised []uuid.UUID
	for i := range 40 {
		id := env.seedPlayer(t, fmt.Sprintf("default%d", i))
		insertRawAvatar(t, env, id, avatar.Default(id.String()))
		defaults = append(defaults, id)
	}
	for i := range 5 {
		id := env.seedPlayer(t, fmt.Sprintf("custom%d", i))
		insertRawAvatar(t, env, id, avatar.Default(fmt.Sprintf("custom-%d", i)))
		customised = append(customised, id)
	}
	// A default with one part changed is a customised avatar.
	tweaked := env.seedPlayer(t, "tweaked")
	spec := avatar.Default(tweaked.String())
	if spec.Options["head"] == "variant01" {
		spec.Options["head"] = "variant02"
	} else {
		spec.Options["head"] = "variant01"
	}
	insertRawAvatar(t, env, tweaked, spec)
	customised = append(customised, tweaked)

	testutil.ApplyMigration(t, dsn, testutil.MigrationDefaultAvatars)

	for _, id := range defaults {
		if storedAvatar(t, env, id) != nil {
			t.Errorf("player %s: stored default was not cleared", id)
		}
	}
	for _, id := range customised {
		if storedAvatar(t, env, id) == nil {
			t.Errorf("player %s: customised avatar was cleared", id)
		}
	}
}

func insertRawAvatar(t *testing.T, env testEnv, player uuid.UUID, spec avatar.Spec) {
	t.Helper()
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(context.Background(),
		`INSERT INTO users.player_profiles (player_id, avatar) VALUES ($1, $2)`, player, raw); err != nil {
		t.Fatalf("insert avatar: %v", err)
	}
}

func TestProfile_UpdateAvatarSurvivesProfileUpsert(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "painter")

	custom := avatar.Default("another-seed")
	if _, err := env.store.UpdateAvatar(ctx, player, custom); err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	name := "Painter"
	profile, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player, DisplayName: &name})
	if err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	if fmt.Sprint(profile.Avatar) != fmt.Sprint(custom) {
		t.Fatalf("a profile upsert must keep the saved avatar")
	}
	if profile.DisplayName == nil || *profile.DisplayName != name {
		t.Fatalf("display name not stored")
	}
}

func TestProfile_InvalidStoredAvatarFallsBack(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "legacy")

	if _, err := env.pool.Exec(ctx,
		`INSERT INTO users.player_profiles (player_id, avatar) VALUES ($1, '{"version":1,"style":"lorelei","options":{"hair":"retired"}}')`,
		player); err != nil {
		t.Fatalf("seed invalid avatar: %v", err)
	}
	profile, err := env.store.GetProfile(ctx, player)
	if err != nil {
		t.Fatalf("GetProfile: %v", err)
	}
	if err := avatar.Validate(profile.Avatar); err != nil {
		t.Fatalf("an invalid stored spec must fall back to a valid default: %v", err)
	}
}

func TestProfile_TitleMustBeUnlocked(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "titled")
	other := env.seedPlayer(t, "other")

	// In progress only: tier 0 is not unlocked.
	if _, err := env.store.UpsertAchievement(ctx, player, "games_played", 0, 2); err != nil {
		t.Fatal(err)
	}
	// Unlocked by someone else.
	if _, err := env.store.UpsertAchievement(ctx, other, "first_win", 1, 1); err != nil {
		t.Fatal(err)
	}

	for _, title := range []string{"games_played", "first_win", "does_not_exist"} {
		title := title
		_, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player, Title: &title})
		if !errors.Is(err, store.ErrTitleNotUnlocked) {
			t.Fatalf("title %q: expected ErrTitleNotUnlocked, got %v", title, err)
		}
	}

	// A rejected title on an existing row leaves the row untouched.
	bio := "kept"
	if _, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player, Bio: &bio}); err != nil {
		t.Fatalf("UpsertProfile: %v", err)
	}
	locked := "first_win"
	if _, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player, Title: &locked}); !errors.Is(err, store.ErrTitleNotUnlocked) {
		t.Fatalf("expected ErrTitleNotUnlocked, got %v", err)
	}
	profile, err := env.store.GetProfile(ctx, player)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Bio == nil || *profile.Bio != bio {
		t.Fatalf("rejected upsert must not change the row")
	}

	if _, err := env.store.UpsertAchievement(ctx, player, "first_win", 1, 1); err != nil {
		t.Fatal(err)
	}
	profile, err = env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player, Title: &locked})
	if err != nil {
		t.Fatalf("unlocked title rejected: %v", err)
	}
	if profile.Title == nil || *profile.Title != locked {
		t.Fatalf("title not stored")
	}
}

func TestProfile_LengthChecks(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "long")

	tooLong := fmt.Sprintf("%0161d", 0)
	if _, err := env.store.UpsertProfile(ctx, store.UpsertProfileParams{PlayerID: player, Bio: &tooLong}); err == nil {
		t.Fatal("the database must reject a bio over 160 characters")
	}
}

// --- Achievements ------------------------------------------------------------

func TestAchievements(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "alice")

	// First upsert creates the row.
	a, err := env.store.UpsertAchievement(ctx, player, "games_played", 1, 1)
	if err != nil {
		t.Fatalf("UpsertAchievement: %v", err)
	}
	if a.AchievementKey != "games_played" {
		t.Errorf("expected games_played, got %s", a.AchievementKey)
	}
	if a.Tier != 1 || a.Progress != 1 {
		t.Errorf("expected tier=1, progress=1, got tier=%d, progress=%d", a.Tier, a.Progress)
	}

	// Upserting again with higher tier updates the row.
	a2, err := env.store.UpsertAchievement(ctx, player, "games_played", 2, 10)
	if err != nil {
		t.Fatalf("UpsertAchievement tier-up: %v", err)
	}
	if a2.Tier != 2 || a2.Progress != 10 {
		t.Errorf("expected tier=2, progress=10, got tier=%d, progress=%d", a2.Tier, a2.Progress)
	}

	// Upserting with lower tier keeps the higher tier.
	a3, err := env.store.UpsertAchievement(ctx, player, "games_played", 1, 10)
	if err != nil {
		t.Fatalf("UpsertAchievement lower tier: %v", err)
	}
	if a3.Tier != 2 {
		t.Errorf("expected tier=2 (kept higher), got tier=%d", a3.Tier)
	}

	achievements, err := env.store.ListAchievements(ctx, player)
	if err != nil {
		t.Fatalf("ListAchievements: %v", err)
	}
	if len(achievements) != 1 {
		t.Errorf("expected 1 achievement, got %d", len(achievements))
	}
}

func TestApplySessionAchievements_OncePerSessionAndPlayer(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "alice")
	session := uuid.New()

	increment := func(current []store.PlayerAchievement) (store.SessionAchievementWrites, error) {
		progress := 0
		for _, a := range current {
			if a.AchievementKey == "games_played" {
				progress = a.Progress
			}
		}
		return store.SessionAchievementWrites{
			Updates: []store.AchievementUpdate{{Key: "games_played", Tier: 1, Progress: progress + 1}},
		}, nil
	}

	applied, err := env.store.ApplySessionAchievements(ctx, session, player, increment)
	if err != nil || !applied {
		t.Fatalf("first apply: applied=%v err=%v", applied, err)
	}

	called := false
	applied, err = env.store.ApplySessionAchievements(ctx, session, player, func(c []store.PlayerAchievement) (store.SessionAchievementWrites, error) {
		called = true
		return increment(c)
	})
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if applied || called {
		t.Errorf("same session applied twice: applied=%v compute called=%v", applied, called)
	}

	// A different session for the same player still counts.
	if applied, err := env.store.ApplySessionAchievements(ctx, uuid.New(), player, increment); err != nil || !applied {
		t.Fatalf("other session: applied=%v err=%v", applied, err)
	}

	rows, err := env.store.ListAchievements(ctx, player)
	if err != nil {
		t.Fatalf("ListAchievements: %v", err)
	}
	if len(rows) != 1 || rows[0].Progress != 2 {
		t.Errorf("expected one games_played row with progress 2, got %+v", rows)
	}
}

// --- Search ------------------------------------------------------------------

func TestFindPlayerByUsername(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.seedPlayer(t, "Alice")

	// Case insensitive search.
	p, err := env.store.FindPlayerByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("FindPlayerByUsername: %v", err)
	}
	if p.Username != "Alice" {
		t.Errorf("expected Alice, got %s", p.Username)
	}

	_, err = env.store.FindPlayerByUsername(ctx, "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent player")
	}
}

// --- Admin -------------------------------------------------------------------

func TestListPlayers(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	env.seedPlayer(t, "alice")
	env.seedPlayer(t, "bob")

	players, err := env.store.ListPlayers(ctx, 50, 0)
	if err != nil {
		t.Fatalf("ListPlayers: %v", err)
	}
	if len(players) != 2 {
		t.Errorf("expected 2 players, got %d", len(players))
	}
}

func TestSetPlayerRole(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "alice")

	if _, err := env.store.SetPlayerRole(ctx, player, store.RoleManager, auditBy(player)); err != nil {
		t.Fatalf("SetPlayerRole to manager: %v", err)
	}

	p, _ := env.store.FindPlayerByUsername(ctx, "alice")
	if p.Role != store.RoleManager {
		t.Errorf("expected manager, got %s", p.Role)
	}
}

// A role change revokes the player's active refresh token families (and only
// theirs); setting the same role again revokes nothing.
func TestSetPlayerRole_RevokesSessionFamilies(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "carol")
	other := env.seedPlayer(t, "dan")
	newFamily := func(owner uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := env.pool.QueryRow(ctx,
			`INSERT INTO player_sessions (player_id, expires_at) VALUES ($1, NOW() + INTERVAL '1 hour') RETURNING id`, owner,
		).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	f1, f2, keep := newFamily(player), newFamily(player), newFamily(other)

	revoked, err := env.store.SetPlayerRole(ctx, player, store.RoleManager, auditBy(player))
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]bool{}
	for _, id := range revoked {
		got[id] = true
	}
	if len(revoked) != 2 || !got[f1] || !got[f2] {
		t.Errorf("revoked = %v, want %s and %s", revoked, f1, f2)
	}
	var reason *string
	if err := env.pool.QueryRow(ctx, `SELECT revoked_reason FROM player_sessions WHERE id = $1`, f1).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason == nil || *reason != "role_changed" {
		t.Errorf("revoked_reason = %v, want role_changed", reason)
	}
	var keepRevoked bool
	if err := env.pool.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM player_sessions WHERE id = $1`, keep).Scan(&keepRevoked); err != nil {
		t.Fatal(err)
	}
	if keepRevoked {
		t.Error("another player's family was revoked")
	}

	newFamily(player)
	if again, err := env.store.SetPlayerRole(ctx, player, store.RoleManager, auditBy(player)); err != nil || len(again) != 0 {
		t.Errorf("same role again: revoked %v, err %v; want none", again, err)
	}
}

func TestSetPlayerRoleCannotDemoteOwner(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	owner := env.seedPlayer(t, "owner")
	if _, err := env.pool.Exec(ctx, `UPDATE players SET role = 'owner' WHERE id = $1`, owner); err != nil {
		t.Fatal(err)
	}

	_, err := env.store.SetPlayerRole(ctx, owner, store.RolePlayer, auditBy(owner))
	if !errors.Is(err, store.ErrForbidden) {
		t.Errorf("expected ErrForbidden when demoting owner, got %v", err)
	}
}

func TestSetPlayerRole_TypedErrors(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	if _, err := env.store.SetPlayerRole(ctx, uuid.New(), store.RoleManager, auditBy(uuid.New())); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("missing player: expected ErrNotFound, got %v", err)
	}

	bot := env.seedPlayer(t, "rolebot")
	if _, err := env.pool.Exec(ctx, `UPDATE players SET is_bot = true WHERE id = $1`, bot); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SetPlayerRole(ctx, bot, store.RoleManager, auditBy(bot)); !errors.Is(err, store.ErrForbidden) {
		t.Errorf("bot to manager: expected ErrForbidden, got %v", err)
	}
	if _, err := env.store.SetPlayerRole(ctx, bot, store.RolePlayer, auditBy(bot)); err != nil {
		t.Errorf("bot to player: %v", err)
	}
}

func TestGetPlayerRole_SoftDeletedIsNotFound(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	id := env.seedPlayer(t, "deletedmgr")
	if _, err := env.pool.Exec(ctx, `UPDATE players SET role = 'manager', deleted_at = NOW() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.GetPlayerRole(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAllowedEmailsCRUD(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	inviter := env.seedPlayer(t, "admin")

	added, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
		Email:     "new@example.com",
		Role:      store.RolePlayer,
		InvitedBy: &inviter,
	}, auditBy(inviter))
	if err != nil {
		t.Fatalf("AddAllowedEmail: %v", err)
	}
	if added.Email != "new@example.com" {
		t.Errorf("expected new@example.com, got %s", added.Email)
	}

	emails, err := env.store.ListAllowedEmails(ctx)
	if err != nil {
		t.Fatalf("ListAllowedEmails: %v", err)
	}
	if len(emails) != 1 {
		t.Errorf("expected 1 email, got %d", len(emails))
	}

	if _, err := env.store.RemoveAllowedEmail(ctx, "new@example.com", store.RolePlayer, auditBy(inviter)); err != nil {
		t.Fatalf("RemoveAllowedEmail: %v", err)
	}

	emails, _ = env.store.ListAllowedEmails(ctx)
	if len(emails) != 0 {
		t.Error("expected 0 emails after removal")
	}
}

// Entries are stored trimmed and lowercased, so a differently typed add
// rewrites the same entry and a differently typed remove finds it.
func TestAllowedEmails_CaseInsensitive(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	inviter := env.seedPlayer(t, "admin")

	added, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
		Email: " Bob@Example.COM ", Role: store.RolePlayer, InvitedBy: &inviter,
	}, auditBy(inviter))
	if err != nil {
		t.Fatalf("AddAllowedEmail: %v", err)
	}
	if added.Email != "bob@example.com" {
		t.Errorf("stored %q, want bob@example.com", added.Email)
	}
	if _, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
		Email: "BOB@example.com", Role: store.RolePlayer, InvitedBy: &inviter,
	}, auditBy(inviter)); err != nil {
		t.Fatalf("re-add: %v", err)
	}
	emails, _ := env.store.ListAllowedEmails(ctx)
	if len(emails) != 1 {
		t.Fatalf("expected 1 entry, got %+v", emails)
	}
	if _, err := env.store.RemoveAllowedEmail(ctx, "  bob@EXAMPLE.com", store.RolePlayer, auditBy(inviter)); err != nil {
		t.Fatalf("RemoveAllowedEmail: %v", err)
	}
	if emails, _ := env.store.ListAllowedEmails(ctx); len(emails) != 0 {
		t.Errorf("expected 0 entries, got %+v", emails)
	}
}

// Migration 036 lowercases and trims existing entries and keeps one row per
// address: the highest role, then no expiry over a later one.
func TestMigrationNormalizesAllowedEmails(t *testing.T) {
	var before []testutil.Migration
	for _, m := range testutil.AllMigrations(t) {
		if m == testutil.MigrationNormalizeEmails {
			break
		}
		before = append(before, m)
	}
	dsn := testutil.NewTestDB(t, before...)
	env := newTestEnvFromDSN(t, dsn)
	ctx := context.Background()

	if _, err := env.pool.Exec(ctx,
		`INSERT INTO allowed_emails (email, role, expires_at) VALUES
		    ('Dana@Example.com', 'player', NULL),
		    (' dana@example.com', 'manager', NOW() + INTERVAL '1 day'),
		    ('DANA@EXAMPLE.COM ', 'manager', NULL),
		    ('Eve@Example.com', 'player', NOW() + INTERVAL '1 day'),
		    ('eve@example.com', 'player', NULL),
		    ('frank@example.com', 'owner', NULL)`,
	); err != nil {
		t.Fatal(err)
	}

	testutil.ApplyMigration(t, dsn, testutil.MigrationNormalizeEmails)

	rows, err := env.pool.Query(ctx,
		`SELECT email, role::text, expires_at IS NULL FROM allowed_emails ORDER BY email`)
	if err != nil {
		t.Fatal(err)
	}
	type entry struct {
		email, role string
		noExpiry    bool
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (entry, error) {
		var e entry
		return e, r.Scan(&e.email, &e.role, &e.noExpiry)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []entry{
		{"dana@example.com", "manager", true},
		{"eve@example.com", "player", true},
		{"frank@example.com", "owner", true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
}

// Removing an invite revokes every active family of the player whose GitHub
// identity has that email (compared without case), in the same
// transaction, and leaves other players' families alone.
func TestRemoveAllowedEmail_RevokesHolderSessions(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	inviter := env.seedPlayer(t, "admin")
	holder := env.seedPlayer(t, "holder")
	other := env.seedPlayer(t, "other")
	for _, p := range []struct {
		id    uuid.UUID
		email string
	}{{holder, "Holder@Example.com"}, {other, "other@example.com"}} {
		if _, err := env.pool.Exec(ctx,
			`INSERT INTO oauth_identities (player_id, provider, provider_id, email)
			 VALUES ($1, 'github', $2, $3)`, p.id, p.id.String(), p.email,
		); err != nil {
			t.Fatal(err)
		}
	}
	family := func(player uuid.UUID, revoked bool) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := env.pool.QueryRow(ctx,
			`INSERT INTO player_sessions (player_id, expires_at, revoked_at)
			 VALUES ($1, NOW() + INTERVAL '1 day', CASE WHEN $2 THEN NOW() END)
			 RETURNING id`, player, revoked,
		).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b := family(holder, false), family(holder, false)
	family(holder, true) // already revoked: not reported again
	otherFam := family(other, false)
	if _, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
		Email: "holder@example.com", Role: store.RolePlayer, InvitedBy: &inviter,
	}, auditBy(inviter)); err != nil {
		t.Fatal(err)
	}

	revoked, err := env.store.RemoveAllowedEmail(ctx, "holder@example.com", store.RolePlayer, auditBy(inviter))
	if err != nil {
		t.Fatalf("RemoveAllowedEmail: %v", err)
	}
	if len(revoked) != 1 || revoked[0].PlayerID != holder {
		t.Fatalf("revoked = %+v, want the holder's families", revoked)
	}
	got := revoked[0].SessionIDs
	if len(got) != 2 || !slices.Contains(got, a) || !slices.Contains(got, b) {
		t.Errorf("revoked families = %v, want %s and %s", got, a, b)
	}
	var reason string
	if err := env.pool.QueryRow(ctx,
		`SELECT revoked_reason FROM player_sessions WHERE id = $1`, a,
	).Scan(&reason); err != nil || reason != "invite_removed" {
		t.Errorf("revoked_reason = %q (%v), want invite_removed", reason, err)
	}
	var otherActive bool
	if err := env.pool.QueryRow(ctx,
		`SELECT revoked_at IS NULL FROM player_sessions WHERE id = $1`, otherFam,
	).Scan(&otherActive); err != nil || !otherActive {
		t.Errorf("another player's family was revoked (active=%v err=%v)", otherActive, err)
	}
}

// A failed revocation rolls the removal back: the invite never disappears
// while its holder stays signed in.
func TestRemoveAllowedEmail_RevocationFailureKeepsInvite(t *testing.T) {
	for name, revoke := range map[string]string{
		"lock players":    `REVOKE SELECT ON oauth_identities FROM svc_user`,
		"revoke sessions": `REVOKE UPDATE ON player_sessions FROM svc_user`,
	} {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t)
			ctx := context.Background()
			inviter := env.seedPlayer(t, "admin")
			if _, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
				Email: "kept@example.com", Role: store.RolePlayer, InvitedBy: &inviter,
			}, auditBy(inviter)); err != nil {
				t.Fatal(err)
			}
			if _, err := env.pool.Exec(ctx, revoke); err != nil {
				t.Fatal(err)
			}

			if _, err := env.store.RemoveAllowedEmail(ctx, "kept@example.com", store.RolePlayer, auditBy(inviter)); err == nil {
				t.Fatal("expected an error")
			}
			if emails, _ := env.store.ListAllowedEmails(ctx); len(emails) != 1 {
				t.Errorf("the invite must stay after a failed revocation, got %+v", emails)
			}
		})
	}
}

func TestRemoveAllowedEmailNotFound(t *testing.T) {
	env := newTestEnv(t)
	_, err := env.store.RemoveAllowedEmail(context.Background(), "nonexistent@example.com", store.RoleOwner, auditBy(uuid.New()))
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

// An entry above the caller's MaxRole is neither rewritten nor removed.
func TestAllowedEmails_RoleCeiling(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	inviter := env.seedPlayer(t, "ceilingowner")

	if _, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
		Email: "owner@example.com", Role: store.RoleOwner, InvitedBy: &inviter, MaxRole: store.RoleOwner,
	}, auditBy(inviter)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	_, err := env.store.AddAllowedEmail(ctx, store.AddAllowedEmailParams{
		Email: "owner@example.com", Role: store.RolePlayer, InvitedBy: &inviter, MaxRole: store.RolePlayer,
	}, auditBy(inviter))
	if !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("rewrite: expected ErrForbidden, got %v", err)
	}
	if _, err := env.store.RemoveAllowedEmail(ctx, "owner@example.com", store.RolePlayer, auditBy(inviter)); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("remove: expected ErrForbidden, got %v", err)
	}
	emails, _ := env.store.ListAllowedEmails(ctx)
	if len(emails) != 1 || emails[0].Role != store.RoleOwner {
		t.Fatalf("entry changed: %+v", emails)
	}
	if _, err := env.store.RemoveAllowedEmail(ctx, "owner@example.com", store.RoleOwner, auditBy(inviter)); err != nil {
		t.Fatalf("owner remove: %v", err)
	}
}

// --- Settings ----------------------------------------------------------------

func TestSettingsDefaultAndUpsert(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	player := env.seedPlayer(t, "alice")

	// Get defaults (no row yet).
	settings, err := env.store.GetPlayerSettings(ctx, player)
	if err != nil {
		t.Fatalf("GetPlayerSettings: %v", err)
	}
	if *settings.Settings.Theme != "obsidian" {
		t.Errorf("expected default theme obsidian, got %s", *settings.Settings.Theme)
	}

	// Upsert custom settings.
	parchment := "parchment"
	vol := 0.5
	updated, err := env.store.UpsertPlayerSettings(ctx, player, store.PlayerSettingMap{
		Theme:        &parchment,
		VolumeMaster: &vol,
	})
	if err != nil {
		t.Fatalf("UpsertPlayerSettings: %v", err)
	}
	if *updated.Settings.Theme != "parchment" {
		t.Errorf("expected parchment theme, got %s", *updated.Settings.Theme)
	}

	// Re-fetch — custom values merged with defaults.
	fetched, _ := env.store.GetPlayerSettings(ctx, player)
	if *fetched.Settings.Theme != "parchment" {
		t.Errorf("expected parchment after re-fetch, got %s", *fetched.Settings.Theme)
	}
	if *fetched.Settings.VolumeMaster != 0.5 {
		t.Errorf("expected volume 0.5, got %f", *fetched.Settings.VolumeMaster)
	}
	// Non-overridden defaults should still be present.
	if *fetched.Settings.Language != "en" {
		t.Errorf("expected default language en, got %s", *fetched.Settings.Language)
	}
}

// The appearance, do-not-disturb and invite preferences persist and merge
// over their defaults like every other key.
func TestSettingsPreferenceKeys(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "prefs")

	defaults, err := env.store.GetPlayerSettings(ctx, player)
	if err != nil {
		t.Fatalf("GetPlayerSettings: %v", err)
	}
	d := defaults.Settings
	if *d.FontFamily != "house" || *d.Accent != "default" || *d.Density != "comfortable" ||
		*d.HighContrast || *d.ColorVision != "default" || *d.AnimationSpeed != "normal" ||
		*d.DNDEnabled || *d.DNDStart != "22:00" || *d.DNDEnd != "08:00" || *d.TimeZone != "" ||
		*d.AllowGameInvites != store.AllowGameInvitesAnyone || *d.FriendsEntry != "floating" ||
		*d.EmojiSkinTone != "default" || *d.HandCardSize != "medium" || *d.TablePerspective != "flat" || !*d.SingleKeyShortcuts ||
		d.Hotkeys != nil || *d.UISoundProfile != "classic" || *d.TableStyle != "material" ||
		*d.CursorStyle != "system" || *d.LobbyMusic != "tavern" {
		t.Fatalf("unexpected preference defaults: %+v", d)
	}

	font, accent, speed, zone, entry := "opendyslexic", "teal", "none", "Europe/Madrid", "header"
	on, off, friends, tone, hand, table := true, false, store.AllowGameInvitesFriendsOnly, "medium-light", "small", "felt"
	chatKey := "Mod+M"
	sounds := "tabletop"
	tilted := "tilted"
	cursor := "tabletop"
	music := "nature"
	if _, err := env.store.UpsertPlayerSettings(ctx, player, store.PlayerSettingMap{
		FontFamily:         &font,
		Accent:             &accent,
		HighContrast:       &on,
		AnimationSpeed:     &speed,
		DNDEnabled:         &on,
		TimeZone:           &zone,
		AllowGameInvites:   &friends,
		FriendsEntry:       &entry,
		EmojiSkinTone:      &tone,
		HandCardSize:       &hand,
		TableStyle:         &table,
		TablePerspective:   &tilted,
		CursorStyle:        &cursor,
		Hotkeys:            map[string]*string{"global.chat": &chatKey, "borderwatch.pass": nil},
		SingleKeyShortcuts: &off,
		UISoundProfile:     &sounds,
		LobbyMusic:         &music,
		HandSort:           map[string]string{"borderwatch": "suit"},
		GameSettings:       map[string]map[string]any{"rootaccess": {"play_without_confirmation": true}},
	}); err != nil {
		t.Fatalf("UpsertPlayerSettings: %v", err)
	}

	got, err := env.store.GetPlayerSettings(ctx, player)
	if err != nil {
		t.Fatalf("GetPlayerSettings: %v", err)
	}
	s := got.Settings
	if *s.FontFamily != font || *s.Accent != accent || !*s.HighContrast || *s.AnimationSpeed != speed ||
		!*s.DNDEnabled || *s.TimeZone != zone || *s.AllowGameInvites != friends || *s.FriendsEntry != entry ||
		*s.EmojiSkinTone != tone || *s.HandCardSize != hand || *s.TablePerspective != tilted || *s.UISoundProfile != sounds ||
		s.HandSort["borderwatch"] != "suit" || s.GameSettings["rootaccess"]["play_without_confirmation"] != true || *s.TableStyle != table || *s.CursorStyle != cursor ||
		*s.LobbyMusic != music {
		t.Fatalf("stored preferences not returned: %+v", s)
	}
	// An unbound action round-trips as an explicit null, not a dropped key.
	if *s.SingleKeyShortcuts || len(s.Hotkeys) != 2 || *s.Hotkeys["global.chat"] != chatKey {
		t.Fatalf("stored hotkeys not returned: %+v", s.Hotkeys)
	}
	if v, ok := s.Hotkeys["borderwatch.pass"]; !ok || v != nil {
		t.Fatalf("unbound hotkey lost: present=%v value=%v", ok, v)
	}
	// Keys the player did not send keep their defaults.
	if *s.Density != "comfortable" || *s.DNDStart != "22:00" {
		t.Fatalf("defaults lost on merge: density=%s dnd_start=%s", *s.Density, *s.DNDStart)
	}
}

// "quiet" is the old name of the "minimal" UI sound profile: a row that still
// holds it (written by an older user-service) reads as "minimal".
func TestSettingsQuietSoundProfileReadsAsMinimal(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "quiet-sounds")

	quiet := "quiet"
	if _, err := env.store.UpsertPlayerSettings(ctx, player, store.PlayerSettingMap{
		UISoundProfile: &quiet,
	}); err != nil {
		t.Fatalf("UpsertPlayerSettings: %v", err)
	}
	got, err := env.store.GetPlayerSettings(ctx, player)
	if err != nil {
		t.Fatalf("GetPlayerSettings: %v", err)
	}
	if *got.Settings.UISoundProfile != "minimal" {
		t.Fatalf("ui_sound_profile: got %q, want minimal", *got.Settings.UISoundProfile)
	}

	for _, profile := range []string{"classic", "tabletop", "minimal", "retro", "off"} {
		if _, err := env.store.UpsertPlayerSettings(ctx, player, store.PlayerSettingMap{
			UISoundProfile: &profile,
		}); err != nil {
			t.Fatalf("UpsertPlayerSettings %s: %v", profile, err)
		}
		got, err := env.store.GetPlayerSettings(ctx, player)
		if err != nil {
			t.Fatalf("GetPlayerSettings: %v", err)
		}
		if *got.Settings.UISoundProfile != profile {
			t.Errorf("ui_sound_profile: got %q, want %q", *got.Settings.UISoundProfile, profile)
		}
	}
}

// A stored privacy value outside its set reads as the most restrictive
// value, never as the open default.
func TestSettingsUnknownPrivacyValuesFailClosed(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "odd-privacy")

	odd := "everyone"
	if _, err := env.store.UpsertPlayerSettings(ctx, player, store.PlayerSettingMap{
		AllowDMs:         &odd,
		AllowGameInvites: &odd,
	}); err != nil {
		t.Fatalf("UpsertPlayerSettings: %v", err)
	}
	got, err := env.store.GetPlayerSettings(ctx, player)
	if err != nil {
		t.Fatalf("GetPlayerSettings: %v", err)
	}
	if *got.Settings.AllowDMs != store.AllowDMsNobody || *got.Settings.AllowGameInvites != store.AllowGameInvitesFriendsOnly {
		t.Fatalf("allow_dms=%q allow_game_invites=%q, want the restrictive values",
			*got.Settings.AllowDMs, *got.Settings.AllowGameInvites)
	}
}

// A lobby music profile this build no longer has reads as the default.
func TestSettingsUnknownLobbyMusicReadsAsDefault(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	player := env.seedPlayer(t, "removed-music")

	removed := "disco"
	if _, err := env.store.UpsertPlayerSettings(ctx, player, store.PlayerSettingMap{
		LobbyMusic: &removed,
	}); err != nil {
		t.Fatalf("UpsertPlayerSettings: %v", err)
	}
	got, err := env.store.GetPlayerSettings(ctx, player)
	if err != nil {
		t.Fatalf("GetPlayerSettings: %v", err)
	}
	if *got.Settings.LobbyMusic != "tavern" {
		t.Fatalf("lobby_music: got %q, want tavern", *got.Settings.LobbyMusic)
	}
}

// Only accepted friends who show their online status are listed; blocks in
// either direction land in blocked, and a pending request counts for neither.
func TestListActivityFriends(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	me := env.seedPlayer(t, "af-me")
	shown := env.seedPlayer(t, "af-shown")
	hidden := env.seedPlayer(t, "af-hidden")
	pending := env.seedPlayer(t, "af-pending")
	blockedByMe := env.seedPlayer(t, "af-blocked-by-me")
	blocksMe := env.seedPlayer(t, "af-blocks-me")

	befriend := func(a, b uuid.UUID) {
		t.Helper()
		if _, err := env.store.SendFriendRequest(ctx, a, b); err != nil {
			t.Fatal(err)
		}
		if _, err := env.store.AcceptFriendRequest(ctx, a, b); err != nil {
			t.Fatal(err)
		}
	}
	befriend(me, shown)
	befriend(hidden, me)
	befriend(me, blockedByMe)
	befriend(me, blocksMe)
	if _, err := env.store.SendFriendRequest(ctx, pending, me); err != nil {
		t.Fatal(err)
	}
	fa := false
	if _, err := env.store.UpsertPlayerSettings(ctx, hidden, store.PlayerSettingMap{ShowOnlineStatus: &fa}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.BlockPlayer(ctx, me, blockedByMe); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.BlockPlayer(ctx, blocksMe, me); err != nil {
		t.Fatal(err)
	}

	friends, blocked, err := env.store.ListActivityFriends(ctx, me)
	if err != nil {
		t.Fatalf("ListActivityFriends: %v", err)
	}
	if len(friends) != 1 || friends[0] != shown {
		t.Fatalf("friends = %v, want [%s]", friends, shown)
	}
	got := map[uuid.UUID]bool{}
	for _, id := range blocked {
		got[id] = true
	}
	if len(blocked) != 2 || !got[blockedByMe] || !got[blocksMe] {
		t.Fatalf("blocked = %v, want %s and %s", blocked, blockedByMe, blocksMe)
	}
}

// show_online_status defaults to visible; only a stored false hides a player.
func TestGetPresenceVisibility(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	noRow := env.seedPlayer(t, "pv-norow")
	shown := env.seedPlayer(t, "pv-shown")
	hidden := env.seedPlayer(t, "pv-hidden")
	otherKey := env.seedPlayer(t, "pv-otherkey")

	tr, fa, dark := true, false, "light"
	if _, err := env.store.UpsertPlayerSettings(ctx, shown, store.PlayerSettingMap{ShowOnlineStatus: &tr}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.UpsertPlayerSettings(ctx, hidden, store.PlayerSettingMap{ShowOnlineStatus: &fa}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.UpsertPlayerSettings(ctx, otherKey, store.PlayerSettingMap{Theme: &dark}); err != nil {
		t.Fatal(err)
	}

	got, err := env.store.GetPresenceVisibility(ctx, []uuid.UUID{noRow, shown, hidden, otherKey})
	if err != nil {
		t.Fatalf("GetPresenceVisibility: %v", err)
	}
	want := map[uuid.UUID]bool{noRow: true, shown: true, hidden: false, otherKey: true}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("player %s: visible=%v, want %v", id, got[id], w)
		}
	}
}
