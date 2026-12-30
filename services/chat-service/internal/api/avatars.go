package api

import (
	"context"
	"log/slog"

	"github.com/recess/services/chat-service/internal/store"
	"github.com/recess/shared/avatar"
)

// AvatarSource returns avatar specs keyed by player id, in one user-service
// call for a whole list. When nil, lists are served without avatars and the
// frontend shows each player's generated default.
type AvatarSource interface {
	Avatars(ctx context.Context, playerIDs []string) (map[string]avatar.Spec, error)
}

// lookupAvatars fetches the avatars of ids; a failure is logged and yields
// no avatars, so the list is still served.
func lookupAvatars(ctx context.Context, src AvatarSource, ids []string) map[string]avatar.Spec {
	if src == nil || len(ids) == 0 {
		return nil
	}
	specs, err := src.Avatars(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "chat: avatars unavailable, serving the list without them", "error", err)
		return nil
	}
	return specs
}

func specFor(specs map[string]avatar.Spec, id string) *avatar.Spec {
	spec, ok := specs[id]
	if !ok {
		return nil
	}
	return &spec
}

// roomMessageView is a room message with its author's avatar.
type roomMessageView struct {
	store.RoomMessage
	Avatar *avatar.Spec `json:"avatar,omitempty"`
}

func withAuthorAvatars(ctx context.Context, src AvatarSource, msgs []store.RoomMessage) []roomMessageView {
	ids := make([]string, len(msgs))
	for i, m := range msgs {
		ids[i] = m.PlayerID.String()
	}
	specs := lookupAvatars(ctx, src, ids)
	out := make([]roomMessageView, len(msgs))
	for i, m := range msgs {
		out[i] = roomMessageView{RoomMessage: m, Avatar: specFor(specs, ids[i])}
	}
	return out
}

// dmConversationView is a DM conversation with the other player's avatar.
type dmConversationView struct {
	store.DMConversation
	OtherAvatar *avatar.Spec `json:"other_avatar,omitempty"`
}

func withOtherAvatars(ctx context.Context, src AvatarSource, convos []store.DMConversation) []dmConversationView {
	ids := make([]string, len(convos))
	for i, c := range convos {
		ids[i] = c.OtherPlayerID.String()
	}
	specs := lookupAvatars(ctx, src, ids)
	out := make([]dmConversationView, len(convos))
	for i, c := range convos {
		out[i] = dmConversationView{DMConversation: c, OtherAvatar: specFor(specs, ids[i])}
	}
	return out
}
