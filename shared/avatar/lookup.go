package avatar

import (
	"context"
	"fmt"
	"time"

	userv1 "github.com/recess/shared/proto/user/v1"
	"google.golang.org/grpc"
)

// MaxLookupIDs caps the player ids of one user.v1.UserService.GetAvatars
// call. It matches the largest player list a service serves (a 500-row
// leaderboard page), so every list costs one call.
const MaxLookupIDs = 500

// LookupTimeout bounds one GetAvatars call. Avatars are decoration: a list
// waits at most this long before it is served without them.
const LookupTimeout = 1 * time.Second

// AvatarsClient is the part of userv1.UserServiceClient that Lookup uses,
// so callers and tests can pass a narrower fake.
type AvatarsClient interface {
	GetAvatars(ctx context.Context, in *userv1.GetAvatarsRequest, opts ...grpc.CallOption) (*userv1.GetAvatarsResponse, error)
}

// Lookup fetches the avatar specs of ids from user-service in one call
// (ids are deduplicated; more than MaxLookupIDs distinct ids are split into
// several calls). Specs that fail Validate are dropped, so a caller never
// serves a spec the frontend would refuse. On error it returns nil and the
// error: callers log it and serve the list without avatars, and the
// frontend falls back to Default, the same face user-service would return.
func Lookup(ctx context.Context, client AvatarsClient, ids []string) (map[string]Spec, error) {
	if client == nil || len(ids) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil, nil
	}

	ctx, cancel := context.WithTimeout(ctx, LookupTimeout)
	defer cancel()

	out := make(map[string]Spec, len(unique))
	for start := 0; start < len(unique); start += MaxLookupIDs {
		end := min(start+MaxLookupIDs, len(unique))
		resp, err := client.GetAvatars(ctx, &userv1.GetAvatarsRequest{PlayerIds: unique[start:end]})
		if err != nil {
			return nil, fmt.Errorf("avatar: GetAvatars: %w", err)
		}
		for id, pb := range resp.GetAvatars() {
			spec := FromProto(pb)
			if Validate(spec) == nil {
				out[id] = spec
			}
		}
	}
	return out, nil
}

// FromProto converts the wire form of a spec.
func FromProto(pb *userv1.AvatarSpec) Spec {
	opts := make(map[string]string, len(pb.GetOptions()))
	for k, v := range pb.GetOptions() {
		opts[k] = v
	}
	return Spec{Version: int(pb.GetVersion()), Style: pb.GetStyle(), Options: opts}
}

// ToProto converts a spec to its wire form.
func ToProto(s Spec) *userv1.AvatarSpec {
	opts := make(map[string]string, len(s.Options))
	for k, v := range s.Options {
		opts[k] = v
	}
	return &userv1.AvatarSpec{Version: int32(s.Version), Style: s.Style, Options: opts} //nolint:gosec // Version is always 1
}

// Equal reports whether two specs are the same avatar.
func Equal(a, b Spec) bool {
	if a.Version != b.Version || a.Style != b.Style || len(a.Options) != len(b.Options) {
		return false
	}
	for k, v := range a.Options {
		if bv, ok := b.Options[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
