package grpc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/avatar"
	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// --- mock store (only methods used by gRPC server) ---------------------------

type mockStore struct {
	store.Store // embed to satisfy interface; unused methods panic
	ban         *store.Ban
	friendship  store.Friendship
	mutes       []store.PlayerMute
	acceptErr   error
	username    string
	hidden      map[uuid.UUID]bool
	// allowInvites is the invitee's stored allow_game_invites; "" = never set.
	allowInvites string
	// allowDMs is the recipient's stored allow_dms; "" = never set.
	allowDMs string
	// friendshipErr and settingsErr make those lookups fail.
	friendshipErr error
	settingsErr   error
	// avatars are stored specs; GetAvatars falls back to the default.
	avatars     map[uuid.UUID]avatar.Spec
	avatarCalls [][]uuid.UUID
}

func (m *mockStore) GetAvatars(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]avatar.Spec, error) {
	m.avatarCalls = append(m.avatarCalls, ids)
	out := make(map[uuid.UUID]avatar.Spec, len(ids))
	for _, id := range ids {
		if s, ok := m.avatars[id]; ok {
			out[id] = s
			continue
		}
		out[id] = avatar.Default(id.String())
	}
	return out, nil
}

func (m *mockStore) GetPlayerSettings(_ context.Context, playerID uuid.UUID) (store.PlayerSettings, error) {
	if m.settingsErr != nil {
		return store.PlayerSettings{}, m.settingsErr
	}
	var settings store.PlayerSettingMap
	if m.allowInvites != "" {
		v := m.allowInvites
		settings.AllowGameInvites = &v
	}
	if m.allowDMs != "" {
		v := m.allowDMs
		settings.AllowDMs = &v
	}
	return store.PlayerSettings{PlayerID: playerID, Settings: settings}, nil
}

func (m *mockStore) GetPresenceVisibility(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = !m.hidden[id]
	}
	return out, nil
}

func (m *mockStore) CheckActiveBan(_ context.Context, _ uuid.UUID) (*store.Ban, error) {
	return m.ban, nil
}
func (m *mockStore) GetFriendship(_ context.Context, _, _ uuid.UUID) (store.Friendship, error) {
	return m.friendship, m.friendshipErr
}
func (m *mockStore) GetMutedPlayers(_ context.Context, _ uuid.UUID) ([]store.PlayerMute, error) {
	return m.mutes, nil
}
func (m *mockStore) GetProfile(_ context.Context, playerID uuid.UUID) (store.PlayerProfile, error) {
	return store.PlayerProfile{PlayerID: playerID, Username: m.username}, nil
}

type mockPublisher struct {
	accepted []store.Friendship
	username string
}

func (p *mockPublisher) PublishFriendshipAccepted(_ context.Context, f store.Friendship, username string) {
	p.accepted = append(p.accepted, f)
	p.username = username
}

func (m *mockStore) AcceptFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) (store.Friendship, error) {
	if m.acceptErr != nil {
		return store.Friendship{}, m.acceptErr
	}
	return store.Friendship{
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      store.FriendshipStatusAccepted,
	}, nil
}

// --- CheckBan ----------------------------------------------------------------

func TestCheckBan_NotBanned(t *testing.T) {
	s := NewServer(&mockStore{ban: nil}, &mockPublisher{})

	resp, err := s.CheckBan(context.Background(), &userv1.CheckBanRequest{
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CheckBan: %v", err)
	}
	if resp.IsBanned {
		t.Error("expected not banned")
	}
}

func TestCheckBan_Banned(t *testing.T) {
	reason := "cheating"
	expiry := time.Now().Add(24 * time.Hour)
	s := NewServer(&mockStore{ban: &store.Ban{
		ID:        uuid.New(),
		Reason:    &reason,
		ExpiresAt: &expiry,
	}}, &mockPublisher{})

	resp, err := s.CheckBan(context.Background(), &userv1.CheckBanRequest{
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CheckBan: %v", err)
	}
	if !resp.IsBanned {
		t.Error("expected banned")
	}
	if resp.Reason != "cheating" {
		t.Errorf("expected reason cheating, got %s", resp.Reason)
	}
	if resp.ExpiresAt == "" {
		t.Error("expected expires_at to be set")
	}
}

func TestCheckBan_BannedNoExpiry(t *testing.T) {
	reason := "permanent"
	s := NewServer(&mockStore{ban: &store.Ban{
		ID:     uuid.New(),
		Reason: &reason,
	}}, &mockPublisher{})

	resp, err := s.CheckBan(context.Background(), &userv1.CheckBanRequest{
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CheckBan: %v", err)
	}
	if !resp.IsBanned {
		t.Error("expected banned")
	}
	if resp.ExpiresAt != "" {
		t.Error("expected empty expires_at for permanent ban")
	}
}

func TestCheckBan_InvalidPlayerID(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})

	_, err := s.CheckBan(context.Background(), &userv1.CheckBanRequest{
		PlayerId: "not-a-uuid",
	})
	if err == nil {
		t.Fatal("expected error for invalid player_id")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

// --- GetFriendship -----------------------------------------------------------

func TestGetFriendship_None(t *testing.T) {
	s := NewServer(&mockStore{friendship: store.Friendship{}}, &mockPublisher{})

	resp, err := s.GetFriendship(context.Background(), &userv1.GetFriendshipRequest{
		PlayerAId: uuid.NewString(),
		PlayerBId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("GetFriendship: %v", err)
	}
	if resp.Status != "none" {
		t.Errorf("expected none, got %s", resp.Status)
	}
}

func TestGetFriendship_Accepted(t *testing.T) {
	a := uuid.New()
	b := uuid.New()
	s := NewServer(&mockStore{friendship: store.Friendship{
		RequesterID: a,
		AddresseeID: b,
		Status:      store.FriendshipStatusAccepted,
	}}, &mockPublisher{})

	resp, err := s.GetFriendship(context.Background(), &userv1.GetFriendshipRequest{
		PlayerAId: a.String(),
		PlayerBId: b.String(),
	})
	if err != nil {
		t.Fatalf("GetFriendship: %v", err)
	}
	if resp.Status != "accepted" {
		t.Errorf("expected accepted, got %s", resp.Status)
	}
	if resp.BlockedBy != "" {
		t.Error("expected no blocked_by for accepted friendship")
	}
}

func TestGetFriendship_Blocked(t *testing.T) {
	blocker := uuid.New()
	s := NewServer(&mockStore{friendship: store.Friendship{
		RequesterID: blocker,
		AddresseeID: uuid.New(),
		Status:      store.FriendshipStatusBlocked,
	}}, &mockPublisher{})

	resp, err := s.GetFriendship(context.Background(), &userv1.GetFriendshipRequest{
		PlayerAId: blocker.String(),
		PlayerBId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("GetFriendship: %v", err)
	}
	if resp.Status != "blocked" {
		t.Errorf("expected blocked, got %s", resp.Status)
	}
	if resp.BlockedBy != blocker.String() {
		t.Errorf("expected blocked_by %s, got %s", blocker, resp.BlockedBy)
	}
}

func TestGetFriendship_InvalidPlayerA(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})

	_, err := s.GetFriendship(context.Background(), &userv1.GetFriendshipRequest{
		PlayerAId: "bad",
		PlayerBId: uuid.NewString(),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

func TestGetFriendship_InvalidPlayerB(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})

	_, err := s.GetFriendship(context.Background(), &userv1.GetFriendshipRequest{
		PlayerAId: uuid.NewString(),
		PlayerBId: "bad",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

// --- GetMutes ----------------------------------------------------------------

func TestGetMutes_Empty(t *testing.T) {
	s := NewServer(&mockStore{mutes: []store.PlayerMute{}}, &mockPublisher{})

	resp, err := s.GetMutes(context.Background(), &userv1.GetMutesRequest{
		PlayerId: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("GetMutes: %v", err)
	}
	if len(resp.MutedPlayerIds) != 0 {
		t.Errorf("expected 0 mutes, got %d", len(resp.MutedPlayerIds))
	}
}

func TestGetMutes_WithMutes(t *testing.T) {
	muter := uuid.New()
	m1, m2 := uuid.New(), uuid.New()
	s := NewServer(&mockStore{mutes: []store.PlayerMute{
		{MuterID: muter, MutedID: m1},
		{MuterID: muter, MutedID: m2},
	}}, &mockPublisher{})

	resp, err := s.GetMutes(context.Background(), &userv1.GetMutesRequest{
		PlayerId: muter.String(),
	})
	if err != nil {
		t.Fatalf("GetMutes: %v", err)
	}
	if len(resp.MutedPlayerIds) != 2 {
		t.Fatalf("expected 2 mutes, got %d", len(resp.MutedPlayerIds))
	}
	if resp.MutedPlayerIds[0] != m1.String() {
		t.Errorf("expected %s, got %s", m1, resp.MutedPlayerIds[0])
	}
}

func TestGetMutes_InvalidPlayerID(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})

	_, err := s.GetMutes(context.Background(), &userv1.GetMutesRequest{
		PlayerId: "bad",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

// --- AcceptFriendRequest -----------------------------------------------------

// Accepting through gRPC (the notification action) must publish the same
// complete friendship.accepted event as the HTTP path.
func TestAcceptFriendRequest_Success(t *testing.T) {
	pub := &mockPublisher{}
	s := NewServer(&mockStore{username: "bob"}, pub)
	requester, addressee := uuid.New(), uuid.New()

	_, err := s.AcceptFriendRequest(context.Background(), &userv1.AcceptFriendRequestRequest{
		RequesterId: requester.String(),
		AddresseeId: addressee.String(),
	})
	if err != nil {
		t.Fatalf("AcceptFriendRequest: %v", err)
	}
	if len(pub.accepted) != 1 {
		t.Fatalf("expected one friendship.accepted publish, got %d", len(pub.accepted))
	}
	if pub.accepted[0].RequesterID != requester || pub.accepted[0].AddresseeID != addressee {
		t.Errorf("wrong ids published: %+v", pub.accepted[0])
	}
	if pub.username != "bob" {
		t.Errorf("addressee username = %q, want bob", pub.username)
	}
}

func TestAcceptFriendRequest_NotFound(t *testing.T) {
	pub := &mockPublisher{}
	s := NewServer(&mockStore{acceptErr: store.ErrNotFound}, pub)

	_, err := s.AcceptFriendRequest(context.Background(), &userv1.AcceptFriendRequestRequest{
		RequesterId: uuid.NewString(),
		AddresseeId: uuid.NewString(),
	})
	if status.Code(err) != codes.NotFound {
		t.Errorf("expected NotFound, got %s", status.Code(err))
	}
	if len(pub.accepted) != 0 {
		t.Errorf("published %d events for a missing request", len(pub.accepted))
	}
}

func TestAcceptFriendRequest_InvalidRequesterID(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})

	_, err := s.AcceptFriendRequest(context.Background(), &userv1.AcceptFriendRequestRequest{
		RequesterId: "bad",
		AddresseeId: uuid.NewString(),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument, got %s", status.Code(err))
	}
}

func TestAcceptFriendRequest_StoreError(t *testing.T) {
	s := NewServer(&mockStore{acceptErr: context.DeadlineExceeded}, &mockPublisher{})

	_, err := s.AcceptFriendRequest(context.Background(), &userv1.AcceptFriendRequestRequest{
		RequesterId: uuid.NewString(),
		AddresseeId: uuid.NewString(),
	})
	if err == nil {
		t.Fatal("expected error when store fails")
	}
	if status.Code(err) != codes.Internal {
		t.Errorf("expected Internal, got %s", status.Code(err))
	}
}

// --- GetPresenceVisibility ---------------------------------------------------

func TestGetPresenceVisibility(t *testing.T) {
	shy, open := uuid.New(), uuid.New()
	s := NewServer(&mockStore{hidden: map[uuid.UUID]bool{shy: true}}, &mockPublisher{})

	resp, err := s.GetPresenceVisibility(context.Background(), &userv1.GetPresenceVisibilityRequest{
		PlayerIds: []string{shy.String(), open.String()},
	})
	if err != nil {
		t.Fatalf("GetPresenceVisibility: %v", err)
	}
	if resp.Visible[shy.String()] || !resp.Visible[open.String()] || len(resp.Visible) != 2 {
		t.Fatalf("unexpected visibility: %v", resp.Visible)
	}
}

func TestGetPresenceVisibility_InvalidInput(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})
	_, err := s.GetPresenceVisibility(context.Background(), &userv1.GetPresenceVisibilityRequest{PlayerIds: []string{"nope"}})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid id: got %v, want InvalidArgument", err)
	}
	ids := make([]string, MaxPresenceVisibilityIDs+1)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	_, err = s.GetPresenceVisibility(context.Background(), &userv1.GetPresenceVisibilityRequest{PlayerIds: ids})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("too many ids: got %v, want InvalidArgument", err)
	}
}

// --- GetAvatars --------------------------------------------------------------

func TestGetAvatars(t *testing.T) {
	custom, plain, unknown := uuid.New(), uuid.New(), uuid.New()
	customSpec := avatar.Default(uuid.NewString())
	m := &mockStore{avatars: map[uuid.UUID]avatar.Spec{custom: customSpec}}
	s := NewServer(m, &mockPublisher{})

	resp, err := s.GetAvatars(context.Background(), &userv1.GetAvatarsRequest{
		PlayerIds: []string{custom.String(), plain.String(), unknown.String(), custom.String()},
	})
	if err != nil {
		t.Fatalf("GetAvatars: %v", err)
	}
	if len(resp.Avatars) != 3 {
		t.Fatalf("got %d avatars, want 3: %v", len(resp.Avatars), resp.Avatars)
	}
	if !avatar.Equal(avatar.FromProto(resp.Avatars[custom.String()]), customSpec) {
		t.Fatal("stored spec not returned")
	}
	// Players without a stored spec, known or not, get the generated default.
	for _, id := range []uuid.UUID{plain, unknown} {
		if !avatar.Equal(avatar.FromProto(resp.Avatars[id.String()]), avatar.Default(id.String())) {
			t.Fatalf("player %s: want the default avatar", id)
		}
	}
	if len(m.avatarCalls) != 1 || len(m.avatarCalls[0]) != 3 {
		t.Fatalf("store calls = %v, want one call with 3 distinct ids", m.avatarCalls)
	}
}

func TestGetAvatars_EmptyInput(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})
	resp, err := s.GetAvatars(context.Background(), &userv1.GetAvatarsRequest{})
	if err != nil {
		t.Fatalf("GetAvatars: %v", err)
	}
	if len(resp.Avatars) != 0 {
		t.Fatalf("got %v, want no avatars", resp.Avatars)
	}
}

func TestGetAvatars_InvalidInput(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})
	_, err := s.GetAvatars(context.Background(), &userv1.GetAvatarsRequest{PlayerIds: []string{"nope"}})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid id: got %v, want InvalidArgument", err)
	}
	ids := make([]string, MaxAvatarIDs)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	if _, err := s.GetAvatars(context.Background(), &userv1.GetAvatarsRequest{PlayerIds: ids}); err != nil {
		t.Fatalf("exactly %d ids: %v", MaxAvatarIDs, err)
	}
	ids = append(ids, uuid.NewString())
	_, err = s.GetAvatars(context.Background(), &userv1.GetAvatarsRequest{PlayerIds: ids})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("too many ids: got %v, want InvalidArgument", err)
	}
}

// --- CanInviteToGame ---------------------------------------------------------

func TestCanInviteToGame(t *testing.T) {
	inviter, invitee := uuid.New(), uuid.New()
	friends := store.Friendship{RequesterID: inviter, AddresseeID: invitee, Status: store.FriendshipStatusAccepted}
	pending := store.Friendship{RequesterID: inviter, AddresseeID: invitee, Status: store.FriendshipStatusPending}
	blocked := store.Friendship{RequesterID: invitee, AddresseeID: inviter, Status: store.FriendshipStatusBlocked}

	cases := []struct {
		name        string
		friendship  store.Friendship
		allow       string
		wantAllowed bool
		wantReason  string
	}{
		{"default lets strangers invite", store.Friendship{}, "", true, ""},
		{"anyone lets strangers invite", store.Friendship{}, store.AllowGameInvitesAnyone, true, ""},
		{"friends_only refuses strangers", store.Friendship{}, store.AllowGameInvitesFriendsOnly, false, InviteDeniedFriendsOnly},
		{"friends_only refuses a pending request", pending, store.AllowGameInvitesFriendsOnly, false, InviteDeniedFriendsOnly},
		{"friends_only lets friends invite", friends, store.AllowGameInvitesFriendsOnly, true, ""},
		{"a block refuses even when anyone may invite", blocked, store.AllowGameInvitesAnyone, false, InviteDeniedBlocked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(&mockStore{friendship: tc.friendship, allowInvites: tc.allow}, &mockPublisher{})
			resp, err := s.CanInviteToGame(context.Background(), &userv1.CanInviteToGameRequest{
				InviterId: inviter.String(),
				InviteeId: invitee.String(),
			})
			if err != nil {
				t.Fatalf("CanInviteToGame: %v", err)
			}
			if resp.Allowed != tc.wantAllowed || resp.Reason != tc.wantReason {
				t.Fatalf("got allowed=%v reason=%q, want allowed=%v reason=%q",
					resp.Allowed, resp.Reason, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}

func TestCanInviteToGame_InvalidInput(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})
	id := uuid.NewString()
	for name, req := range map[string]*userv1.CanInviteToGameRequest{
		"bad inviter": {InviterId: "nope", InviteeId: id},
		"bad invitee": {InviterId: id, InviteeId: "nope"},
		"self invite": {InviterId: id, InviteeId: id},
	} {
		if _, err := s.CanInviteToGame(context.Background(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: got %v, want InvalidArgument", name, err)
		}
	}
}

// --- CanSendDirectMessage ----------------------------------------------------

func TestCanSendDirectMessage(t *testing.T) {
	sender, recipient := uuid.New(), uuid.New()
	friends := store.Friendship{RequesterID: sender, AddresseeID: recipient, Status: store.FriendshipStatusAccepted}
	pending := store.Friendship{RequesterID: sender, AddresseeID: recipient, Status: store.FriendshipStatusPending}
	blockedBySender := store.Friendship{RequesterID: sender, AddresseeID: recipient, Status: store.FriendshipStatusBlocked}
	blockedByRecipient := store.Friendship{RequesterID: recipient, AddresseeID: sender, Status: store.FriendshipStatusBlocked}

	cases := []struct {
		name        string
		friendship  store.Friendship
		allow       string
		wantAllowed bool
		wantReason  string
	}{
		{"default lets strangers send", store.Friendship{}, "", true, ""},
		{"anyone lets strangers send", store.Friendship{}, store.AllowDMsAnyone, true, ""},
		{"unknown value behaves as anyone", store.Friendship{}, "everyone", true, ""},
		{"friends_only refuses strangers", store.Friendship{}, store.AllowDMsFriendsOnly, false, DMDeniedFriendsOnly},
		{"friends_only refuses a pending request", pending, store.AllowDMsFriendsOnly, false, DMDeniedFriendsOnly},
		{"friends_only lets friends send", friends, store.AllowDMsFriendsOnly, true, ""},
		{"nobody refuses strangers", store.Friendship{}, store.AllowDMsNobody, false, DMDeniedNobody},
		{"nobody refuses friends", friends, store.AllowDMsNobody, false, DMDeniedNobody},
		{"a block by the recipient refuses", blockedByRecipient, store.AllowDMsAnyone, false, DMDeniedBlocked},
		{"a block by the sender refuses", blockedBySender, store.AllowDMsAnyone, false, DMDeniedBlocked},
		{"a block wins over nobody", blockedByRecipient, store.AllowDMsNobody, false, DMDeniedBlocked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(&mockStore{friendship: tc.friendship, allowDMs: tc.allow}, &mockPublisher{})
			resp, err := s.CanSendDirectMessage(context.Background(), &userv1.CanSendDirectMessageRequest{
				SenderId:    sender.String(),
				RecipientId: recipient.String(),
			})
			if err != nil {
				t.Fatalf("CanSendDirectMessage: %v", err)
			}
			if resp.Allowed != tc.wantAllowed || resp.Reason != tc.wantReason {
				t.Fatalf("got allowed=%v reason=%q, want allowed=%v reason=%q",
					resp.Allowed, resp.Reason, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}

func TestCanSendDirectMessage_InvalidInput(t *testing.T) {
	s := NewServer(&mockStore{}, &mockPublisher{})
	id := uuid.NewString()
	for name, req := range map[string]*userv1.CanSendDirectMessageRequest{
		"bad sender":    {SenderId: "nope", RecipientId: id},
		"bad recipient": {SenderId: id, RecipientId: "nope"},
		"empty ids":     {},
		"self message":  {SenderId: id, RecipientId: id},
	} {
		if _, err := s.CanSendDirectMessage(context.Background(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: got %v, want InvalidArgument", name, err)
		}
	}
}

func TestCanSendDirectMessage_StoreError(t *testing.T) {
	req := &userv1.CanSendDirectMessageRequest{SenderId: uuid.NewString(), RecipientId: uuid.NewString()}
	for name, st := range map[string]*mockStore{
		"friendship": {friendshipErr: errors.New("db down")},
		"settings":   {settingsErr: errors.New("db down")},
	} {
		s := NewServer(st, &mockPublisher{})
		if _, err := s.CanSendDirectMessage(context.Background(), req); status.Code(err) != codes.Internal {
			t.Errorf("%s: got %v, want Internal", name, err)
		}
	}
}
