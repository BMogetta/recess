package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	sharedmw "github.com/recess/shared/middleware"
)

func TestSendFriendRequest(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	requester := uuid.New()
	target := uuid.New()

	path := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, target)
	rec := postJSONAs(t, router, path, requester, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify friendship stored.
	if _, ok := st.friendships[friendKey(requester, target)]; !ok {
		t.Fatal("friendship not stored")
	}
}

// A blocked player (either direction) cannot send a friend request, which
// would otherwise reach the blocker as a notification.
func TestSendFriendRequest_Blocked(t *testing.T) {
	for _, blockerIsTarget := range []bool{true, false} {
		st := newMockStore()
		router := newTestRouter(st)
		requester := uuid.New()
		target := uuid.New()
		if blockerIsTarget {
			_, _ = st.BlockPlayer(context.Background(), target, requester)
		} else {
			_, _ = st.BlockPlayer(context.Background(), requester, target)
		}

		path := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, target)
		rec := postJSONAs(t, router, path, requester, sharedmw.RolePlayer, nil)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("blockerIsTarget=%v: expected 403, got %d: %s", blockerIsTarget, rec.Code, rec.Body.String())
		}
		if f, ok := st.friendships[friendKey(requester, target)]; ok && f.Status == store.FriendshipStatusPending {
			t.Fatalf("blockerIsTarget=%v: pending request stored despite block", blockerIsTarget)
		}
	}
}

func TestSendFriendRequest_SelfRequest(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/friends/%s", player, player)
	rec := postJSONAs(t, router, path, player, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAcceptFriendRequest(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	requester := uuid.New()
	addressee := uuid.New()

	// Seed a pending request.
	sendPath := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, addressee)
	postJSONAs(t, router, sendPath, requester, sharedmw.RolePlayer, nil)

	// Accept as the addressee.
	acceptPath := fmt.Sprintf("/api/v1/players/%s/friends/%s/accept", addressee, requester)
	rec := putJSONAs(t, router, acceptPath, addressee, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAcceptFriendRequest_NotFound(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	addressee := uuid.New()
	requester := uuid.New()

	// No pending request exists.
	path := fmt.Sprintf("/api/v1/players/%s/friends/%s/accept", addressee, requester)
	rec := putJSONAs(t, router, path, addressee, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeclineFriendRequest(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	requester := uuid.New()
	addressee := uuid.New()

	// Seed pending request.
	sendPath := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, addressee)
	postJSONAs(t, router, sendPath, requester, sharedmw.RolePlayer, nil)

	declinePath := fmt.Sprintf("/api/v1/players/%s/friends/%s/decline", addressee, requester)
	rec := deleteJSONAs(t, router, declinePath, addressee, sharedmw.RolePlayer)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRemoveFriend(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	requester := uuid.New()
	addressee := uuid.New()

	// Create and accept friendship.
	sendPath := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, addressee)
	postJSONAs(t, router, sendPath, requester, sharedmw.RolePlayer, nil)

	acceptPath := fmt.Sprintf("/api/v1/players/%s/friends/%s/accept", addressee, requester)
	putJSONAs(t, router, acceptPath, addressee, sharedmw.RolePlayer, nil)

	// Remove as requester.
	removePath := fmt.Sprintf("/api/v1/players/%s/friends/%s", requester, addressee)
	rec := deleteJSONAs(t, router, removePath, requester, sharedmw.RolePlayer)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBlockPlayer(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	target := uuid.New()

	path := fmt.Sprintf("/api/v1/players/%s/block/%s", player, target)
	rec := postJSONAs(t, router, path, player, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBlockPlayer_SelfBlock(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/block/%s", player, player)
	rec := postJSONAs(t, router, path, player, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUnblockPlayer(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player := uuid.New()
	target := uuid.New()

	// Block first.
	blockPath := fmt.Sprintf("/api/v1/players/%s/block/%s", player, target)
	postJSONAs(t, router, blockPath, player, sharedmw.RolePlayer, nil)

	// Unblock.
	unblockPath := fmt.Sprintf("/api/v1/players/%s/block/%s", player, target)
	rec := deleteJSONAs(t, router, unblockPath, player, sharedmw.RolePlayer)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestListBlockedPlayers(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player, target, other := uuid.New(), uuid.New(), uuid.New()
	postJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/block/%s", player, target), player, sharedmw.RolePlayer, nil)
	// A block someone else placed on the player is not in their list.
	postJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/block/%s", other, player), other, sharedmw.RolePlayer, nil)

	rec := getJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/blocks", player), player, sharedmw.RolePlayer)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var list []store.BlockedPlayer
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 || list[0].PlayerID != target {
		t.Fatalf("expected only the blocked target, got %+v", list)
	}

	// After unblocking, the list is empty (an array, not null).
	deleteJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/block/%s", player, target), player, sharedmw.RolePlayer)
	rec = getJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/blocks", player), player, sharedmw.RolePlayer)
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Fatalf("expected [], got %s", got)
	}
}

func TestListBlockedPlayers_OnlyOwnList(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)

	player, caller := uuid.New(), uuid.New()
	for _, role := range []string{sharedmw.RolePlayer, sharedmw.RoleManager} {
		rec := getJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/blocks", player), caller, role)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("role %s: expected 403, got %d: %s", role, rec.Code, rec.Body.String())
		}
	}
}

func TestSendFriendRequest_AlreadyFriendsEitherDirection(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		st := newMockStore()
		router := newTestRouter(st)
		alice, bob := uuid.New(), uuid.New()
		from, to := alice, bob
		if reverse {
			from, to = bob, alice
		}
		_, _ = st.SendFriendRequest(context.Background(), alice, bob)
		_, _ = st.AcceptFriendRequest(context.Background(), alice, bob)

		rec := postJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/friends/%s", from, to), from, sharedmw.RolePlayer, nil)

		if rec.Code != http.StatusConflict {
			t.Fatalf("reverse=%v: expected 409, got %d: %s", reverse, rec.Code, rec.Body.String())
		}
		if _, ok := st.friendships[friendKey(bob, alice)]; ok {
			t.Fatalf("reverse=%v: a second row was stored for an existing friendship", reverse)
		}
	}
}

func TestSendFriendRequest_DuplicateSameDirection(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	alice, bob := uuid.New(), uuid.New()
	path := fmt.Sprintf("/api/v1/players/%s/friends/%s", alice, bob)

	if rec := postJSONAs(t, router, path, alice, sharedmw.RolePlayer, nil); rec.Code != http.StatusCreated {
		t.Fatalf("first request: expected 201, got %d", rec.Code)
	}
	if rec := postJSONAs(t, router, path, alice, sharedmw.RolePlayer, nil); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate request: expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

// When the target already asked the caller, the caller's request accepts
// theirs instead of opening a second pending request the other way.
func TestSendFriendRequest_ReversePendingIsAccepted(t *testing.T) {
	st := newMockStore()
	router := newTestRouter(st)
	alice, bob := uuid.New(), uuid.New()
	_, _ = st.SendFriendRequest(context.Background(), alice, bob)

	rec := postJSONAs(t, router, fmt.Sprintf("/api/v1/players/%s/friends/%s", bob, alice), bob, sharedmw.RolePlayer, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if f := st.friendships[friendKey(alice, bob)]; f.Status != store.FriendshipStatusAccepted {
		t.Errorf("alice's request status = %q, want accepted", f.Status)
	}
	if _, ok := st.friendships[friendKey(bob, alice)]; ok {
		t.Error("a reverse pending row was stored")
	}
}
