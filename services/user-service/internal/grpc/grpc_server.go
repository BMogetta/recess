package grpc

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/social"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/avatar"
	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements userv1.UserServiceServer.
type Server struct {
	userv1.UnimplementedUserServiceServer
	store store.Store
	pub   social.AcceptedPublisher
}

func NewServer(st store.Store, pub social.AcceptedPublisher) *Server {
	return &Server{store: st, pub: pub}
}

// CheckBan is called by ws-gateway before it upgrades a WebSocket.
func (s *Server) CheckBan(ctx context.Context, req *userv1.CheckBanRequest) (*userv1.CheckBanResponse, error) {
	playerID, err := uuid.Parse(req.PlayerId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid player_id: %v", err)
	}

	ban, err := s.store.CheckActiveBan(ctx, playerID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to check ban: %v", err)
	}

	if ban == nil {
		return &userv1.CheckBanResponse{IsBanned: false}, nil
	}

	resp := &userv1.CheckBanResponse{
		IsBanned: true,
	}
	if ban.Reason != nil {
		resp.Reason = *ban.Reason
	}
	if ban.ExpiresAt != nil {
		resp.ExpiresAt = ban.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return resp, nil
}

// AcceptFriendRequest is called by notification-service when a friend_request
// notification action is accepted.
func (s *Server) AcceptFriendRequest(ctx context.Context, req *userv1.AcceptFriendRequestRequest) (*userv1.AcceptFriendRequestResponse, error) {
	requesterID, err := uuid.Parse(req.RequesterId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid requester_id: %v", err)
	}
	addresseeID, err := uuid.Parse(req.AddresseeId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid addressee_id: %v", err)
	}

	if _, err := social.AcceptFriendRequest(ctx, s.store, s.pub, requesterID, addresseeID, ""); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "friend request not found")
		}
		return nil, status.Errorf(codes.Internal, "accept friend request: %v", err)
	}

	return &userv1.AcceptFriendRequestResponse{}, nil
}

// DeclineFriendRequest is called by notification-service when a
// friend_request notification action is declined.
func (s *Server) DeclineFriendRequest(ctx context.Context, req *userv1.DeclineFriendRequestRequest) (*userv1.DeclineFriendRequestResponse, error) {
	requesterID, err := uuid.Parse(req.RequesterId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid requester_id: %v", err)
	}
	addresseeID, err := uuid.Parse(req.AddresseeId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid addressee_id: %v", err)
	}

	if err := s.store.DeclineFriendRequest(ctx, requesterID, addresseeID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "friend request not found")
		}
		return nil, status.Errorf(codes.Internal, "decline friend request: %v", err)
	}

	return &userv1.DeclineFriendRequestResponse{}, nil
}

// MaxPresenceVisibilityIDs caps one GetPresenceVisibility call.
const MaxPresenceVisibilityIDs = 200

// GetPresenceVisibility is called by ws-gateway before it shows a player
// online to someone else.
func (s *Server) GetPresenceVisibility(ctx context.Context, req *userv1.GetPresenceVisibilityRequest) (*userv1.GetPresenceVisibilityResponse, error) {
	if len(req.PlayerIds) > MaxPresenceVisibilityIDs {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d player_ids", MaxPresenceVisibilityIDs)
	}
	ids := make([]uuid.UUID, 0, len(req.PlayerIds))
	for _, raw := range req.PlayerIds {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid player_id: %v", err)
		}
		ids = append(ids, id)
	}
	visible, err := s.store.GetPresenceVisibility(ctx, ids)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get presence visibility: %v", err)
	}
	out := make(map[string]bool, len(visible))
	for id, v := range visible {
		out[id.String()] = v
	}
	return &userv1.GetPresenceVisibilityResponse{Visible: out}, nil
}

// MaxAvatarIDs caps one GetAvatars call; it matches avatar.MaxLookupIDs,
// the largest player list a caller serves.
const MaxAvatarIDs = avatar.MaxLookupIDs

// GetAvatars is called by game-server, chat-service and rating-service to
// put avatars in the player lists they serve, one call per list. Every
// requested id is answered: the stored spec, or the generated default.
func (s *Server) GetAvatars(ctx context.Context, req *userv1.GetAvatarsRequest) (*userv1.GetAvatarsResponse, error) {
	if len(req.PlayerIds) > MaxAvatarIDs {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d player_ids", MaxAvatarIDs)
	}
	ids := make([]uuid.UUID, 0, len(req.PlayerIds))
	seen := make(map[uuid.UUID]struct{}, len(req.PlayerIds))
	for _, raw := range req.PlayerIds {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid player_id: %v", err)
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	specs, err := s.store.GetAvatars(ctx, ids)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get avatars: %v", err)
	}
	out := make(map[string]*userv1.AvatarSpec, len(specs))
	for id, spec := range specs {
		out[id.String()] = avatar.ToProto(spec)
	}
	return &userv1.GetAvatarsResponse{Avatars: out}, nil
}

// Reasons CanInviteToGame gives when it refuses an invite.
const (
	InviteDeniedBlocked     = "blocked"
	InviteDeniedFriendsOnly = "friends_only"
)

// CanInviteToGame is the server-side gate for game invites. A block in either
// direction always refuses; otherwise the invitee's allow_game_invites
// setting decides whether a non-friend may invite them.
func (s *Server) CanInviteToGame(ctx context.Context, req *userv1.CanInviteToGameRequest) (*userv1.CanInviteToGameResponse, error) {
	inviterID, err := uuid.Parse(req.InviterId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid inviter_id: %v", err)
	}
	inviteeID, err := uuid.Parse(req.InviteeId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid invitee_id: %v", err)
	}
	if inviterID == inviteeID {
		return nil, status.Error(codes.InvalidArgument, "inviter and invitee are the same player")
	}

	friendship, err := s.store.GetFriendship(ctx, inviterID, inviteeID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get friendship: %v", err)
	}
	if friendship.Status == store.FriendshipStatusBlocked {
		return &userv1.CanInviteToGameResponse{Reason: InviteDeniedBlocked}, nil
	}

	settings, err := s.store.GetPlayerSettings(ctx, inviteeID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get settings: %v", err)
	}
	// Anything but the known open value fails closed as friends_only.
	friendsOnly := settings.Settings.AllowGameInvites != nil &&
		*settings.Settings.AllowGameInvites != store.AllowGameInvitesAnyone
	if friendsOnly && friendship.Status != store.FriendshipStatusAccepted {
		return &userv1.CanInviteToGameResponse{Reason: InviteDeniedFriendsOnly}, nil
	}
	return &userv1.CanInviteToGameResponse{Allowed: true}, nil
}

// Reasons CanSendDirectMessage gives when it refuses a DM.
const (
	DMDeniedBlocked     = "blocked"
	DMDeniedNobody      = "nobody"
	DMDeniedFriendsOnly = "friends_only"
)

// CanSendDirectMessage is the server-side gate for direct messages. A block in
// either direction always refuses; otherwise the recipient's allow_dms
// setting decides: nobody refuses everyone, friends_only refuses anyone who
// is not an accepted friend.
func (s *Server) CanSendDirectMessage(ctx context.Context, req *userv1.CanSendDirectMessageRequest) (*userv1.CanSendDirectMessageResponse, error) {
	senderID, err := uuid.Parse(req.SenderId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid sender_id: %v", err)
	}
	recipientID, err := uuid.Parse(req.RecipientId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid recipient_id: %v", err)
	}
	if senderID == recipientID {
		return nil, status.Error(codes.InvalidArgument, "sender and recipient are the same player")
	}

	friendship, err := s.store.GetFriendship(ctx, senderID, recipientID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get friendship: %v", err)
	}
	if friendship.Status == store.FriendshipStatusBlocked {
		return &userv1.CanSendDirectMessageResponse{Reason: DMDeniedBlocked}, nil
	}

	settings, err := s.store.GetPlayerSettings(ctx, recipientID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get settings: %v", err)
	}
	allow := store.AllowDMsAnyone
	if settings.Settings.AllowDMs != nil {
		allow = *settings.Settings.AllowDMs
	}
	// Only the known open values let a DM through: anything else the store
	// might return fails closed as nobody.
	switch allow {
	case store.AllowDMsAnyone:
	case store.AllowDMsFriendsOnly:
		if friendship.Status != store.FriendshipStatusAccepted {
			return &userv1.CanSendDirectMessageResponse{Reason: DMDeniedFriendsOnly}, nil
		}
	default:
		return &userv1.CanSendDirectMessageResponse{Reason: DMDeniedNobody}, nil
	}
	return &userv1.CanSendDirectMessageResponse{Allowed: true}, nil
}

// ListActivityFriends is called by game-server to list the games of a
// player's friends. Friends who hide their online status, and friends in a
// block with the player, are left out; blocked_ids lists every player in a
// block with the player so game-server can withhold Watch from their rooms.
func (s *Server) ListActivityFriends(ctx context.Context, req *userv1.ListActivityFriendsRequest) (*userv1.ListActivityFriendsResponse, error) {
	playerID, err := uuid.Parse(req.PlayerId)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid player_id: %v", err)
	}
	friends, blocked, err := s.store.ListActivityFriends(ctx, playerID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list activity friends: %v", err)
	}
	return &userv1.ListActivityFriendsResponse{
		FriendIds:  uuidStrings(friends),
		BlockedIds: uuidStrings(blocked),
	}, nil
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
